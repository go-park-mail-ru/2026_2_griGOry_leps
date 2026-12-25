package delivery

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=usecase.go -destination=usecase_mock_test.go -package=delivery

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type AuthUsecase interface {
	Register(ctx context.Context, email, password, firstName, phone string) (domain.User, domain.Session, error)
	Login(ctx context.Context, login, password string) (domain.User, domain.Session, error)
	Logout(ctx context.Context, sessionID string) error
	Me(ctx context.Context, sessionID string) (domain.User, error)
}

type ProfileUsecase interface {
	Profile(ctx context.Context, userID int32) (domain.Profile, error)
	UpdateProfile(ctx context.Context, userID int32, upd domain.ProfileUpdate) (domain.Profile, error)
	ChangePassword(ctx context.Context, userID int32, sessionID, current, next string) error
	UploadAvatar(ctx context.Context, userID int32, data []byte) (string, error)
}

type PasswordResetUsecase interface {
	RequestReset(ctx context.Context, login string) error
	CheckToken(ctx context.Context, token string) (string, error)
	ResetPassword(ctx context.Context, token, password string) error
}

type EmailVerificationUsecase interface {
	Verify(ctx context.Context, token string) (domain.EmailVerifyResult, error)
	Resend(ctx context.Context, userID int32) (string, time.Duration, error)
	ResendByToken(ctx context.Context, token string) (string, time.Duration, error)
	CancelEmailChange(ctx context.Context, userID int32) error
}

type CardEventUsecase interface {
	Record(ctx context.Context, batch domain.CardEventBatch) error
}

type AdUsecase interface {
	List(ctx context.Context, p domain.ListAdsParams) (domain.AdPage, error)
	ListMine(ctx context.Context, f domain.MyAdFilter) (domain.MyAdPage, error)
}

type SellerUsecase interface {
	Profile(ctx context.Context, id int32) (domain.SellerProfile, error)
	Listings(ctx context.Context, f domain.SellerAdFilter) (domain.SellerAdPage, error)
	Reviews(ctx context.Context, f domain.ReviewFilter) (domain.ReviewPage, error)
	ReviewedOrderListings(ctx context.Context, buyerID, orderID int32) ([]int32, error)
	CreateOrderReview(ctx context.Context, review domain.OrderReview) error
	Report(ctx context.Context, report domain.SellerReport) error
	Stats(ctx context.Context, id int32) (domain.SellerStats, error)
}

type AddressUsecase interface {
	List(ctx context.Context, userID int32) ([]domain.Address, error)
	Create(ctx context.Context, userID int32, in domain.AddressInput) (domain.Address, error)
	Update(ctx context.Context, userID, id int32, in domain.AddressInput) (domain.Address, error)
	Delete(ctx context.Context, userID, id int32) error
}

type CityUsecase interface {
	Search(ctx context.Context, query string) ([]domain.City, error)
}

type ListingUsecase interface {
	View(ctx context.Context, id int32, viewer domain.Viewer) (domain.Listing, error)
	Get(ctx context.Context, id, viewerID int32) (domain.Listing, error)
	Create(ctx context.Context, userID int32, f domain.ListingFields, publish bool) (domain.Listing, error)
	Update(ctx context.Context, userID, id int32, f domain.ListingFields, publish *bool) (domain.Listing, error)
	Delete(ctx context.Context, userID, id int32) error
	Close(ctx context.Context, userID, id int32, reason string) (domain.Listing, error)
	UploadPhoto(ctx context.Context, userID int32, data []byte) (domain.ListingPhoto, error)
	Categories(ctx context.Context) ([]domain.CategoryNode, error)
}

type CartUsecase interface {
	Get(ctx context.Context, userID int32) (domain.Cart, error)
	Add(ctx context.Context, userID, listingID int32) (int, error)
	BulkAdd(ctx context.Context, userID int32, ids []int32) (int, []int32, error)
	Remove(ctx context.Context, userID int32, ids []int32) (int, error)
}

type OrderUsecase interface {
	List(ctx context.Context, userID int32) ([]domain.OrderSummary, error)
	Quote(ctx context.Context, userID int32, ids []int32) (domain.CheckoutQuote, error)
	Create(ctx context.Context, userID int32, in domain.OrderInput) (domain.Order, error)
	Get(ctx context.Context, userID, id int32) (domain.Order, error)
	Pay(ctx context.Context, userID, id int32, method string) (domain.Order, error)
	TestPayment(ctx context.Context, token string, success bool) (int32, error)
	PaymentPage(ctx context.Context, token string) (domain.Order, error)
}

type UserLookup interface {
	Users(ctx context.Context, ids []int32) ([]domain.UserCard, error)
}

type SessionChecker interface {
	Me(ctx context.Context, sessionID string) (domain.User, error)
}

type FavoritesUsecase interface {
	List(ctx context.Context, userID int32) ([]domain.Ad, error)
	Add(ctx context.Context, userID, listingID int32) error
	Remove(ctx context.Context, userID, listingID int32) error
}

type OnlineConfAccess interface {
	CheckAdmin(ctx context.Context, userID int32) error
}
