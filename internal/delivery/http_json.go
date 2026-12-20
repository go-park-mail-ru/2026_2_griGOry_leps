package delivery

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

//go:generate go tool easyjson -output_filename http_json_easyjson.go .
//go:generate go run ../../scripts/easyjson-field-names.go

//easyjson:json
type stringResponse map[string]string

//easyjson:json
type promotionPaymentResponse domain.PromotionPayment

//easyjson:json
type promotionPlansResponse []domain.PromotionPlan

//easyjson:json
type suggestionsResponse struct {
	Items []string `json:"items"`
}

//easyjson:json
type authUserJSON struct {
	ID            int32  `json:"id"`
	Email         string `json:"email"`
	FirstName     string `json:"first_name"`
	Phone         string `json:"phone"`
	EmailVerified bool   `json:"email_verified"`
}

//easyjson:json
type verifiedEmailJSON struct {
	Email   string `json:"email"`
	Changed bool   `json:"changed"`
}

//easyjson:json
type userIDJSON struct {
	UserID int32 `json:"user_id"`
}

//easyjson:json
type unavailableListingsJSON struct {
	Error      string  `json:"error"`
	ListingIDs []int32 `json:"listing_ids"`
}

//easyjson:json
type orderConflictJSON struct {
	Error       string `json:"error"`
	OrderID     int32  `json:"order_id"`
	OrderNumber int32  `json:"order_number"`
}

//easyjson:json
type addressJSON struct {
	ID        int32  `json:"id"`
	City      string `json:"city"`
	Street    string `json:"street"`
	House     string `json:"house"`
	Apartment string `json:"apartment"`
	Comment   string `json:"comment"`
	IsDefault bool   `json:"is_default"`
}

//easyjson:json
type addressListJSON []addressJSON

//easyjson:json
type cityListJSON []cityResponse

//easyjson:json
type categoryListJSON []categoryNodeResponse

type adCardJSON struct {
	MapPoint    *mapPointJSON `json:"map_point,omitempty"`
	Promoted    bool          `json:"promoted,omitempty"`
	ID          int32         `json:"id"`
	Title       string        `json:"title"`
	Price       *string       `json:"price"`
	IsFree      bool          `json:"is_free"`
	ImageURL    *string       `json:"image_url"`
	City        string        `json:"city"`
	HasDelivery bool          `json:"has_delivery"`
	CategoryID  int32         `json:"category_id"`
	CreatedAt   time.Time     `json:"created_at"`
}

type myAdCardJSON struct {
	adCardJSON
	Status          string    `json:"status"`
	CloseReason     *string   `json:"close_reason"`
	RejectionReason *string   `json:"rejection_reason"`
	UpdatedAt       time.Time `json:"updated_at"`
	ViewsCount      int64     `json:"views_count"`
}

type favoriteCardJSON struct {
	adCardJSON
	Status string `json:"status"`
}

//easyjson:json
type publicAdsJSON struct {
	Items      []adCardJSON `json:"items"`
	Total      int          `json:"total"`
	Limit      int          `json:"limit"`
	Offset     int          `json:"offset"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

//easyjson:json
type myAdsJSON struct {
	Items  []myAdCardJSON `json:"items"`
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
	Counts map[string]int `json:"counts"`
}

//easyjson:json
type favoritesJSON struct {
	Items []favoriteCardJSON `json:"items"`
}

type sellerCategoryJSON struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

//easyjson:json
type sellerAdsJSON struct {
	Items      []adCardJSON         `json:"items"`
	Total      int                  `json:"total"`
	Limit      int                  `json:"limit"`
	Offset     int                  `json:"offset"`
	Categories []sellerCategoryJSON `json:"categories"`
}

type reviewAuthorJSON struct {
	ID        int32   `json:"id"`
	FirstName string  `json:"first_name"`
	AvatarURL *string `json:"avatar_url"`
}

type reviewJSON struct {
	ID           int32            `json:"id"`
	Author       reviewAuthorJSON `json:"author"`
	Rating       float64          `json:"rating"`
	Text         string           `json:"text"`
	ListingTitle *string          `json:"listing_title"`
	Photos       []string         `json:"photos"`
	CreatedAt    time.Time        `json:"created_at"`
}

//easyjson:json
type reviewsJSON struct {
	Items        []reviewJSON   `json:"items"`
	Total        int            `json:"total"`
	Limit        int            `json:"limit"`
	Offset       int            `json:"offset"`
	Rating       float64        `json:"rating"`
	Distribution map[string]int `json:"distribution"`
}

//easyjson:json
type moderationListJSON struct {
	Items      []moderationRequestResponse `json:"items"`
	NextCursor *string                     `json:"next_cursor"`
}

//easyjson:json
type moderationDetailJSON struct {
	Listing     listingResponse `json:"listing"`
	Revision    int64           `json:"revision"`
	RequestedAt time.Time       `json:"requested_at"`
}

//easyjson:json
type searchSettingsJSON struct {
	MaxQueryLength    *int64 `json:"max_query_length"`
	PriceSortEnabled  bool   `json:"price_sort_enabled"`
	SearchButtonColor string `json:"search_button_color"`
}

//easyjson:json
type onlineconfEntryJSON domain.OnlineconfEntry

//easyjson:json
type onlineconfEntriesJSON []domain.OnlineconfEntry

//easyjson:json
type onlineconfHistoryJSON []domain.OnlineconfChange

//easyjson:json
type flagJSON struct {
	Enabled bool `json:"enabled"`
}

type onlineconfErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

//easyjson:json
type onlineconfErrorJSON struct {
	Error onlineconfErrorDetail `json:"error"`
}

//easyjson:json
type autoReplyRequest struct {
	Enabled *bool   `json:"enabled"`
	Text    *string `json:"text"`
}

//easyjson:json
type chatSendRequest struct {
	Text string `json:"text"`
}

//easyjson:json
type chatReadRequest struct {
	Through int32 `json:"through_message_id"`
}

//easyjson:json
type autoReplyResponse domain.SellerAutoReply

//easyjson:json
type chatSentResponse domain.ChatSent

//easyjson:json
type chatPageResponse struct {
	Items      []chatResponse `json:"items"`
	NextBefore int32          `json:"next_before"`
}

//easyjson:json
type chatHistoryResponse struct {
	Chat    chatResponse         `json:"chat"`
	Items   []domain.ChatMessage `json:"items"`
	HasMore bool                 `json:"has_more"`
}

type chatListingResponse struct {
	domain.ChatListing
	Price *string `json:"price"`
}

//easyjson:json
type chatResponse struct {
	domain.Chat
	Listing chatListingResponse `json:"listing"`
}
