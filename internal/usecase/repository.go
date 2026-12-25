package usecase

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type CardEventRepository interface {
	Insert(ctx context.Context, batch domain.CardEventBatch) error
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
}

type OnlineConfAdminRepository interface {
	IsAdmin(ctx context.Context, userID int32) (bool, error)
	Grant(ctx context.Context, userID int32, grantedBy *int32) (bool, error)
}

type UserRepository interface {
	Create(ctx context.Context, email, passwordHash, firstName, phone string) (domain.User, error)
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByPhone(ctx context.Context, phone string) (domain.User, error)
	GetByID(ctx context.Context, id int32) (domain.User, error)
	GetProfile(ctx context.Context, id int32) (domain.Profile, error)
	GetCards(ctx context.Context, ids []int32) ([]domain.UserCard, error)
	UpdateProfile(ctx context.Context, id int32, upd domain.ProfileUpdate) error
	LockByID(ctx context.Context, id int32) error
	GetPasswordHashForUpdate(ctx context.Context, id int32) (string, error)
	UpdatePassword(ctx context.Context, id int32, passwordHash string) error
	SetEmailVerified(ctx context.Context, id int32) error
	SetPendingEmail(ctx context.Context, id int32, email *string) error
	ConfirmPendingEmail(ctx context.Context, id int32) error
	GetAvatarForUpdate(ctx context.Context, id int32) (string, error)
	UpdateAvatar(ctx context.Context, id int32, avatar string) error
}

// UserDirectory отдаёт публичные данные пользователей, которыми владеет auth.
// Неизвестные ID в результат не попадают.
type UserDirectory interface {
	Users(ctx context.Context, ids []int32) (map[int32]domain.UserCard, error)
}

type SessionRepository interface {
	Create(ctx context.Context, id string, userID int32, expiresAt time.Time) error
	GetByID(ctx context.Context, id string) (domain.Session, error)
	Delete(ctx context.Context, id string) error
	DeleteOthers(ctx context.Context, userID int32, keepID string) error
	DeleteAll(ctx context.Context, userID int32) error
}

type PasswordResetRepository interface {
	Create(ctx context.Context, tokenHash string, userID int32, expiresAt time.Time) error
	HasCreatedSince(ctx context.Context, userID int32, since time.Time) (bool, error)
	Get(ctx context.Context, tokenHash string) (domain.PasswordReset, error)
	GetForUpdate(ctx context.Context, tokenHash string) (domain.PasswordReset, error)
	UseAll(ctx context.Context, userID int32) error
}

type EmailVerificationRepository interface {
	Create(ctx context.Context, tokenHash string, userID int32, email string, expiresAt time.Time) error
	LastCreatedAt(ctx context.Context, userID int32) (time.Time, error)
	Get(ctx context.Context, tokenHash string) (domain.EmailVerification, error)
	GetForUpdate(ctx context.Context, tokenHash string) (domain.EmailVerification, error)
	UseAll(ctx context.Context, userID int32) error
}

type Mailer interface {
	SendPasswordReset(ctx context.Context, to, link string) error
	SendEmailVerification(ctx context.Context, to, link string) error
}

type EmailVerifier interface {
	IssueLink(ctx context.Context, userID int32, email string) (send func(), err error)
	RevokeLinks(ctx context.Context, userID int32) error
}

type FileStorage interface {
	Save(ctx context.Context, name string, data []byte) error
	Delete(ctx context.Context, name string) error
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type AdRepository interface {
	List(ctx context.Context, f domain.AdFilter) ([]domain.Ad, int, error)
	ListByUser(ctx context.Context, f domain.MyAdFilter) ([]domain.Ad, map[string]int, error)
}

type SellerRepository interface {
	Get(ctx context.Context, id int32) (domain.SellerProfile, error)
	ListAds(ctx context.Context, f domain.SellerAdFilter) (domain.SellerAdPage, error)
	ListReviews(ctx context.Context, f domain.ReviewFilter) (domain.ReviewPage, error)
	ReviewedOrderListings(ctx context.Context, buyerID, orderID int32) ([]int32, error)
	CreateOrderReview(ctx context.Context, review domain.OrderReview) error
	CreateReport(ctx context.Context, report domain.SellerReport) error
	Stats(ctx context.Context, id int32) (domain.SellerStats, error)
}

// SellerStatsSource отдаёт рейтинг продавца; для auth это вызов в ads.
type SellerStatsSource interface {
	SellerStats(ctx context.Context, userID int32) (domain.SellerStats, error)
}

type AddressRepository interface {
	List(ctx context.Context, userID int32) ([]domain.Address, error)
	Count(ctx context.Context, userID int32) (int, error)
	GetForUpdate(ctx context.Context, userID, id int32) (domain.Address, error)
	Create(ctx context.Context, a domain.Address) (domain.Address, error)
	Update(ctx context.Context, a domain.Address) (domain.Address, error)
	Delete(ctx context.Context, userID, id int32) error
	ClearDefault(ctx context.Context, userID int32) error
	PromoteOldest(ctx context.Context, userID, exceptID int32) error
	LockUser(ctx context.Context, userID int32) error
}

type CityRepository interface {
	Search(ctx context.Context, prefix string, limit int) ([]domain.City, error)
}

type ListingRepository interface {
	RecordView(ctx context.Context, id int32, viewer domain.Viewer) (int64, error)
	Get(ctx context.Context, id, viewerID int32) (domain.Listing, error)
	GetStateForUpdate(ctx context.Context, id int32) (domain.ListingState, error)
	Create(ctx context.Context, s domain.ListingState) (int32, error)
	Update(ctx context.Context, id int32, s domain.ListingState) error
	SetPhotos(ctx context.Context, userID, listingID int32, photoIDs []int32) ([]string, error)
	Delete(ctx context.Context, id int32) ([]string, error)
	Close(ctx context.Context, id int32, reason string) error
	IsLeafCategory(ctx context.Context, id int32) (bool, error)
	CategoryAllowsDelivery(ctx context.Context, id int32) (bool, error)
	ListCategories(ctx context.Context) ([]domain.Category, error)
	CreatePhoto(ctx context.Context, userID int32, url string) (int32, error)
	DeleteStalePhotos(ctx context.Context, before time.Time) ([]string, error)
	ActiveOrder(ctx context.Context, listingID int32) (int32, bool, error)
}

type CartRepository interface {
	Entries(ctx context.Context, userID int32) ([]domain.CartEntry, error)
	EntriesByIDs(ctx context.Context, userID int32, ids []int32) ([]domain.CartEntry, error)
	LockListings(ctx context.Context, ids []int32) error
	ListingForCart(ctx context.Context, userID, listingID int32) (domain.CartListing, error)
	Add(ctx context.Context, userID, listingID, sellerID int32) error
	Remove(ctx context.Context, userID int32, ids []int32) error
	Count(ctx context.Context, userID int32) (int, error)
}

type OrderRepository interface {
	List(ctx context.Context, buyerID int32) ([]domain.OrderSummary, error)
	LockBuyer(ctx context.Context, buyerID int32) error
	FindByKey(ctx context.Context, buyerID int32, key string) (int32, bool, error)
	CancelOwnOverlapping(ctx context.Context, buyerID int32, listingIDs []int32) error
	Create(ctx context.Context, o domain.Order, key string) (int32, error)
	Get(ctx context.Context, id int32) (domain.Order, error)
	GetForUpdate(ctx context.Context, id int32) (domain.Order, error)
	IDByToken(ctx context.Context, token string) (int32, error)
	UpdatePayment(ctx context.Context, o domain.Order) error
	MarkSold(ctx context.Context, orderID int32) error
	Due(ctx context.Context, now time.Time) ([]int32, error)
}

type PurchaseNotifier interface {
	NotifyPurchase(ctx context.Context, orderID, buyerID int32, notices []domain.PurchaseNotice) error
}

type OnlineconfRepository interface {
	Get(context.Context, int) (domain.OnlineconfEntry, error)
	History(context.Context, int) ([]domain.OnlineconfChange, error)
	Create(ctx context.Context, actor int32, entry domain.OnlineconfEntry) (domain.OnlineconfEntry, error)
	Update(ctx context.Context, actor int32, id int, patch domain.OnlineconfPatch) (domain.OnlineconfEntry, error)
	Search(ctx context.Context, filter domain.OnlineconfFilter) ([]domain.OnlineconfEntry, error)
	Delete(ctx context.Context, actor int32, id int) error
}
