package domain

import "time"

const (
	AdStatusActive   = "active"
	AdStatusRejected = "rejected"

	AdSortNewest    = "newest"
	AdSortPriceAsc  = "price_asc"
	AdSortPriceDesc = "price_desc"
)

type Ad struct {
	Location        Coordinates
	FeedAt          time.Time
	Promoted        bool
	FeedScore       int64
	ViewsCount      int64
	ID              int32
	UserID          int32
	CategoryID      int32
	Title           string
	Description     string
	Price           *int64 // в копейках
	City            string
	HasDelivery     bool
	IsFree          bool
	ImageURL        string
	Status          string
	RejectionReason string
	CloseReason     string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type AdFilter struct {
	Bounds         *MapBounds
	Personalized   bool
	CursorPromoted bool
	Viewer         Viewer
	FeedAt         *time.Time
	CursorScore    int64
	Query          string
	CategoryID     int32
	CategoryIDs    []int32
	City           string
	PriceMin       *int64
	PriceMax       *int64
	HasDelivery    *bool
	Sort           string
	Limit          int
	Offset         int
	CursorTime     *time.Time
	CursorID       int32
}

type AdPage struct {
	Items      []Ad
	Total      int
	Limit      int
	Offset     int
	NextCursor string
}

var AdStatuses = []string{
	AdStatusDraft, AdStatusModeration, AdStatusRejected, AdStatusActive, AdStatusClosed, AdStatusSold,
}

type MyAdFilter struct {
	UserID int32
	Status string
	Limit  int
	Offset int
}

type MyAdPage struct {
	AdPage
	Counts map[string]int
}

type ListAdsParams struct {
	Bounds      *MapBounds
	Viewer      Viewer
	Query       string
	CategoryID  int32
	CategoryIDs []int32
	City        string
	PriceMin    string
	PriceMax    string
	HasDelivery *bool
	Sort        string
	Limit       int
	Offset      int
	Cursor      string
}
