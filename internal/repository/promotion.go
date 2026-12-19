package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const promotionColumns = `payment_id, ad_id, price_kopecks, duration_hours, paid_at, expires_at`

func scanPromotion(row *sql.Row, missing error) (domain.PromotionPayment, error) {
	var p domain.PromotionPayment
	err := row.Scan(&p.PaymentID, &p.ListingID, &p.PriceKopecks, &p.DurationHours, &p.PaidAt, &p.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, missing
	}
	return p, err
}

func (r *ListingRepository) StartPromotion(ctx context.Context, id int32, price, hours int) (domain.PromotionPayment, error) {
	// A stale checkout must never confirm a different price under the same ID.
	const cancelOld = `
 UPDATE listing_promotion SET cancelled_at=statement_timestamp()
 WHERE ad_id=$1 AND paid_at IS NULL AND cancelled_at IS NULL
   AND (price_kopecks <> $2 OR duration_hours <> $3)`
	if _, err := conn(ctx, r.db).ExecContext(ctx, cancelOld, id, price, hours); err != nil {
		return domain.PromotionPayment{}, err
	}
	const query = `
 INSERT INTO listing_promotion(ad_id,price_kopecks,duration_hours)
 SELECT $1,$2,$3 WHERE NOT EXISTS (
   SELECT 1 FROM listing_promotion WHERE ad_id=$1 AND cancelled_at IS NULL AND expires_at > statement_timestamp()
 )
 ON CONFLICT (ad_id) WHERE paid_at IS NULL AND cancelled_at IS NULL
 DO UPDATE SET ad_id=EXCLUDED.ad_id
 RETURNING ` + promotionColumns
	return scanPromotion(conn(ctx, r.db).QueryRowContext(ctx, query, id, price, hours), domain.ErrPromotionActive)
}

func (r *ListingRepository) ConfirmPromotion(ctx context.Context, id int32, paymentID int64) (domain.PromotionPayment, error) {
	const query = `
 UPDATE listing_promotion
 SET paid_at=COALESCE(paid_at,statement_timestamp()),
     expires_at=COALESCE(expires_at,statement_timestamp()+duration_hours * interval '1 hour')
 WHERE ad_id=$1 AND payment_id=$2 AND cancelled_at IS NULL
 RETURNING ` + promotionColumns
	return scanPromotion(conn(ctx, r.db).QueryRowContext(ctx, query, id, paymentID), domain.ErrPromotionPaymentNotFound)
}
