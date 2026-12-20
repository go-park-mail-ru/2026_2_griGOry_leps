package domain

import (
	"errors"
	"time"
)

var (
	ErrPromotionPlan            = errors.New("invalid promotion duration")
	ErrPromotionActive          = errors.New("listing already promoted")
	ErrPromotionPaymentNotFound = errors.New("promotion payment not found")
)

type PromotionPlan struct {
	Days         int `json:"days"`
	PriceKopecks int `json:"price_kopecks"`
}

func PromotionPlans() []PromotionPlan {
	return []PromotionPlan{
		{Days: 3, PriceKopecks: 9900},
		{Days: 7, PriceKopecks: 19900},
		{Days: 14, PriceKopecks: 34900},
	}
}

type PromotionPayment struct {
	PaymentID     int64      `json:"payment_id"`
	ListingID     int32      `json:"listing_id"`
	PriceKopecks  int        `json:"price_kopecks"`
	DurationHours int        `json:"duration_hours"`
	PaidAt        *time.Time `json:"paid_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
}
