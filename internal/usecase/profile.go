package usecase

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const (
	maxAboutLength  = 500
	maxAvatarPixels = 4096 * 4096
)

var cityFormat = regexp.MustCompile(`^\p{L}[\p{L} .'-]{0,99}$`)

type ProfileUsecase struct {
	users    UserRepository
	sessions SessionRepository
	resets   PasswordResetRepository
	verifier EmailVerifier
	avatars  FileStorage
	stats    SellerStatsSource
	tx       Transactor
}

func NewProfileUsecase(users UserRepository, sessions SessionRepository, resets PasswordResetRepository,
	verifier EmailVerifier, avatars FileStorage, stats SellerStatsSource, tx Transactor) *ProfileUsecase {
	return &ProfileUsecase{users: users, sessions: sessions, resets: resets, verifier: verifier, avatars: avatars, stats: stats, tx: tx}
}

func (uc *ProfileUsecase) Profile(ctx context.Context, userID int32) (domain.Profile, error) {
	return uc.profileWithStats(ctx, userID)
}

// profileWithStats дополняет профиль рейтингом из ads. Без ответа ads рейтинг нулевой:
// по /api/me фронт определяет, вошёл ли пользователь, и ошибка там выглядела бы как разлогин.
func (uc *ProfileUsecase) profileWithStats(ctx context.Context, userID int32) (domain.Profile, error) {
	p, err := uc.users.GetProfile(ctx, userID)
	if err != nil {
		return domain.Profile{}, err
	}
	stats, err := uc.stats.SellerStats(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "seller stats", "err", err)
		stats = domain.SellerStats{}
	}
	p.Rating, p.ReviewsCount = stats.Rating, stats.ReviewsCount
	return p, nil
}

func (uc *ProfileUsecase) UpdateProfile(ctx context.Context, userID int32, upd domain.ProfileUpdate) (domain.Profile, error) {
	if err := normalizeProfileUpdate(&upd); err != nil {
		return domain.Profile{}, err
	}

	var sendLink func()
	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := uc.users.LockByID(ctx, userID); err != nil {
			return err
		}

		before, err := uc.users.GetByID(ctx, userID)
		if err != nil {
			return err
		}

		if upd.Email != nil {
			email := *upd.Email
			switch {
			case email == before.Email:
				upd.Email = nil
				if before.PendingEmail != "" {
					if err := uc.users.SetPendingEmail(ctx, userID, nil); err != nil {
						return err
					}
					if err := uc.verifier.RevokeLinks(ctx, userID); err != nil {
						return err
					}
				}
			case !before.EmailVerified:
				if sendLink, err = uc.verifier.IssueLink(ctx, userID, email); err != nil {
					return err
				}
			default:
				upd.Email = nil
				if email != before.PendingEmail {
					if err := uc.checkEmailFree(ctx, userID, email); err != nil {
						return err
					}
					if sendLink, err = uc.verifier.IssueLink(ctx, userID, email); err != nil {
						return err
					}
					if err := uc.users.SetPendingEmail(ctx, userID, &email); err != nil {
						return err
					}
				}
			}
		}

		if err := uc.users.UpdateProfile(ctx, userID, upd); err != nil {
			return err
		}
		if upd.Email != nil {
			return uc.resets.UseAll(ctx, userID)
		}
		return nil
	})
	if err != nil {
		return domain.Profile{}, err
	}

	if sendLink != nil {
		sendLink()
	}
	return uc.profileWithStats(ctx, userID)
}

func (uc *ProfileUsecase) checkEmailFree(ctx context.Context, userID int32, email string) error {
	other, err := uc.users.GetByEmail(ctx, email)
	switch {
	case errors.Is(err, domain.ErrUserNotFound):
		return nil
	case err != nil:
		return err
	case other.ID != userID:
		return domain.ErrEmailTaken
	}
	return nil
}

func normalizeProfileUpdate(upd *domain.ProfileUpdate) error {
	if upd.FirstName != nil {
		name := normalizeFirstName(*upd.FirstName)
		if err := checkPublicFirstName(name); err != nil {
			return err
		}
		upd.FirstName = &name
	}

	if upd.Phone != nil {
		phone := normalizePhone(*upd.Phone)
		if !isValidPhone(phone) {
			return domain.ErrInvalidPhone
		}
		upd.Phone = &phone
	}

	if upd.Email != nil {
		email := normalizeEmail(*upd.Email)
		if !isValidEmail(email) {
			return domain.ErrInvalidEmail
		}
		upd.Email = &email
	}

	if upd.CityID != nil && *upd.CityID <= 0 {
		return domain.ErrInvalidCity
	}

	if upd.City != nil {
		city := normalizeCity(*upd.City)
		if city != "" && !cityFormat.MatchString(city) {
			return domain.ErrInvalidCityName
		}
		upd.City = &city
	}

	if upd.About != nil {
		about := strings.TrimSpace(*upd.About)
		if utf8.RuneCountInString(about) > maxAboutLength {
			return domain.ErrAboutTooLong
		}
		upd.About = &about
	}

	return nil
}

func normalizeCity(city string) string {
	city = strings.Join(strings.Fields(city), " ")
	first, size := utf8.DecodeRuneInString(city)
	if size == 0 {
		return ""
	}
	return strings.ToUpper(string(first)) + city[size:]
}

func (uc *ProfileUsecase) ChangePassword(ctx context.Context, userID int32, sessionID, current, next string) error {
	user, err := uc.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)); err != nil {
		return domain.ErrWrongPassword
	}
	if err := checkPassword(next); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		actual, err := uc.users.GetPasswordHashForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		if actual != user.PasswordHash {
			return domain.ErrWrongPassword
		}
		if err := uc.users.UpdatePassword(ctx, userID, string(hash)); err != nil {
			return err
		}
		if err := uc.resets.UseAll(ctx, userID); err != nil {
			return err
		}
		if err := uc.users.SetPendingEmail(ctx, userID, nil); err != nil {
			return err
		}
		if err := uc.verifier.RevokeLinks(ctx, userID); err != nil {
			return err
		}
		return uc.sessions.DeleteOthers(ctx, userID, sessionID)
	})
}

func (uc *ProfileUsecase) UploadAvatar(ctx context.Context, userID int32, data []byte) (string, error) {
	ext, err := imageExt(data)
	if err != nil {
		return "", err
	}

	token, err := generateToken()
	if err != nil {
		return "", err
	}
	name := token[:32] + ext

	if err := uc.avatars.Save(ctx, name, data); err != nil {
		return "", err
	}

	var old string
	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		old, err = uc.users.GetAvatarForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		return uc.users.UpdateAvatar(ctx, userID, name)
	})
	if err != nil {
		uc.removeAvatar(ctx, name)
		return "", err
	}

	if old != "" {
		uc.removeAvatar(ctx, old)
	}
	return name, nil
}

func (uc *ProfileUsecase) removeAvatar(ctx context.Context, name string) {
	if err := uc.avatars.Delete(ctx, name); err != nil {
		slog.WarnContext(ctx, "delete avatar", "file", name, "err", err)
	}
}

func imageExt(data []byte) (string, error) {
	ext, err := uploadImageExtension(data)
	if err != nil {
		return "", err
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", domain.ErrInvalidImage
	}
	return ext, nil
}

func uploadImageExtension(data []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case errors.Is(err, image.ErrFormat):
		return "", domain.ErrUnsupportedImage
	case err != nil:
		return "", domain.ErrInvalidImage
	case format != "jpeg" && format != "png":
		return "", domain.ErrUnsupportedImage
	}

	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", domain.ErrInvalidImage
	}
	if cfg.Width > maxAvatarPixels/cfg.Height {
		return "", domain.ErrImageTooLarge
	}

	if format == "png" {
		return ".png", nil
	}
	return ".jpg", nil
}
