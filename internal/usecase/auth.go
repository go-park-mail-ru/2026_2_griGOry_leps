package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const (
	sessionTTL       = 7 * 24 * time.Hour
	maxPasswordBytes = 72
)

var (
	phoneFormat     = regexp.MustCompile(`^\+7\d{10}$`)
	firstNameFormat = regexp.MustCompile(`^[A-Za-zА-Яа-яЁё0-9_. -]{2,50}$`)
)

var dummyPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

type AuthUsecase struct {
	users    UserRepository
	sessions SessionRepository
	verifier EmailVerifier
	tx       Transactor
}

func NewAuthUsecase(users UserRepository, sessions SessionRepository, verifier EmailVerifier, tx Transactor) *AuthUsecase {
	return &AuthUsecase{users: users, sessions: sessions, verifier: verifier, tx: tx}
}

func (uc *AuthUsecase) Register(ctx context.Context, email, password, firstName, phone string) (domain.User, domain.Session, error) {
	email = normalizeEmail(email)
	firstName = normalizeFirstName(firstName)
	phone = normalizePhone(phone)

	if !isValidEmail(email) {
		return domain.User{}, domain.Session{}, domain.ErrInvalidEmail
	}
	if err := checkPublicFirstName(firstName); err != nil {
		return domain.User{}, domain.Session{}, err
	}
	if !isValidPhone(phone) {
		return domain.User{}, domain.Session{}, domain.ErrInvalidPhone
	}
	if err := checkPassword(password); err != nil {
		return domain.User{}, domain.Session{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, domain.Session{}, err
	}

	var user domain.User
	var session domain.Session
	var sendLink func()
	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		user, err = uc.users.Create(ctx, email, string(hash), firstName, phone)
		if err != nil {
			return err
		}

		session, err = newSession(user.ID)
		if err != nil {
			return err
		}
		if err := uc.sessions.Create(ctx, session.ID, session.UserID, session.ExpiresAt); err != nil {
			return err
		}

		sendLink, err = uc.verifier.IssueLink(ctx, user.ID, user.Email)
		return err
	})
	if err != nil {
		return domain.User{}, domain.Session{}, err
	}

	sendLink()

	user.PasswordHash = ""

	return user, session, nil
}

func (uc *AuthUsecase) Login(ctx context.Context, login, password string) (domain.User, domain.Session, error) {
	login = strings.TrimSpace(login)

	var user domain.User
	var err error

	if strings.Contains(login, "@") {
		user, err = uc.users.GetByEmail(ctx, normalizeEmail(login))
	} else {
		user, err = uc.users.GetByPhone(ctx, normalizePhone(login))
	}

	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
			return domain.User{}, domain.Session{}, domain.ErrInvalidLogin
		}
		return domain.User{}, domain.Session{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return domain.User{}, domain.Session{}, domain.ErrInvalidLogin
	}

	session, err := newSession(user.ID)
	if err != nil {
		return domain.User{}, domain.Session{}, err
	}

	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		hash, err := uc.users.GetPasswordHashForUpdate(ctx, user.ID)
		if err != nil {
			return err
		}
		if hash != user.PasswordHash {
			return domain.ErrInvalidLogin
		}
		return uc.sessions.Create(ctx, session.ID, session.UserID, session.ExpiresAt)
	})
	if err != nil {
		return domain.User{}, domain.Session{}, err
	}

	user.PasswordHash = ""

	return user, session, nil
}

func (uc *AuthUsecase) Logout(ctx context.Context, sessionID string) error {
	return uc.sessions.Delete(ctx, sessionID)
}

func (uc *AuthUsecase) Me(ctx context.Context, sessionID string) (domain.User, error) {
	session, err := uc.sessions.GetByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrSessionNotFound) {
			return domain.User{}, domain.ErrSessionExpired
		}
		return domain.User{}, err
	}

	if time.Now().After(session.ExpiresAt) {
		if err := uc.sessions.Delete(ctx, sessionID); err != nil {
			return domain.User{}, err
		}
		return domain.User{}, domain.ErrSessionExpired
	}

	return uc.users.GetByID(ctx, session.UserID)
}

func (uc *AuthUsecase) Users(ctx context.Context, ids []int32) ([]domain.UserCard, error) {
	return uc.users.GetCards(ctx, ids)
}

func newSession(userID int32) (domain.Session, error) {
	token, err := generateToken()
	if err != nil {
		return domain.Session{}, err
	}

	return domain.Session{
		ID:        token,
		UserID:    userID,
		ExpiresAt: time.Now().Add(sessionTTL),
	}, nil
}

func checkPassword(password string) error {
	if len(password) > maxPasswordBytes {
		return domain.ErrPasswordTooLong
	}
	if !isStrongPassword(password) {
		return domain.ErrWeakPassword
	}
	return nil
}

func normalizeFirstName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

func checkFirstName(name string) error {
	if name == "" {
		return domain.ErrMissingFirstName
	}
	if !firstNameFormat.MatchString(name) {
		return domain.ErrInvalidFirstName
	}
	return nil
}

var profaneNameWord = regexp.MustCompile(`^(бля($|[дт])|пизд|ху[йеёияю]|нахуй|похуй|[её]ба|[её]бл|[её]бн|за[её]б|на[её]б|пид[ао]р|сука$|мудак|гандон|залуп|fuck|shit$|blyat|pizd|khuy|nahui|eblan|suka$)`)

var nameLookalikes = strings.NewReplacer(
	"a", "а", "b", "в", "c", "с", "e", "е", "h", "н", "k", "к",
	"m", "м", "o", "о", "p", "р", "t", "т", "x", "х", "y", "у",
)

func checkPublicFirstName(name string) error {
	if err := checkFirstName(name); err != nil {
		return err
	}

	for _, word := range strings.Fields(strings.ToLower(name)) {
		word = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return r
			}
			return -1
		}, word)
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
			word = nameLookalikes.Replace(word)
		}
		if profaneNameWord.MatchString(word) {
			return domain.ErrProfaneFirstName
		}
	}
	return nil
}

func isStrongPassword(password string) bool {
	if utf8.RuneCountInString(password) < 8 {
		return false
	}

	var hasUpper, hasLower, hasDigit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}

	return hasUpper && hasLower && hasDigit
}

func isValidEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func normalizePhone(phone string) string {
	var digits strings.Builder
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		}
	}
	d := digits.String()

	switch {
	case len(d) == 11 && (d[0] == '7' || d[0] == '8'):
		return "+7" + d[1:]
	case len(d) == 10:
		return "+7" + d
	}
	return d
}

func isValidPhone(phone string) bool {
	return phoneFormat.MatchString(phone)
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
