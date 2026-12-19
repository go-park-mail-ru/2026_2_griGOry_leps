package usecase

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type PromotionRepository interface {
	GetStateForUpdate(context.Context, int32) (domain.ListingState, error)
	StartPromotion(context.Context, int32, int, int) (domain.PromotionPayment, error)
	ConfirmPromotion(context.Context, int32, int64) (domain.PromotionPayment, error)
}

type PromotionUsecase struct {
	repo PromotionRepository
	tx   Transactor
}

func NewPromotionUsecase(repo PromotionRepository, tx Transactor) *PromotionUsecase {
	return &PromotionUsecase{repo: repo, tx: tx}
}

// A zero payment ID starts checkout. Both steps serialize against listing closure.
func (u *PromotionUsecase) Payment(ctx context.Context, userID, listingID int32, paymentID int64, days int) (domain.PromotionPayment, error) {
	var payment domain.PromotionPayment
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		state, err := u.repo.GetStateForUpdate(ctx, listingID)
		if err != nil {
			return err
		}
		if state.UserID != userID {
			return domain.ErrForbidden
		}
		if state.Status != domain.AdStatusActive {
			return domain.ErrListingNotActive
		}
		if paymentID == 0 {
			for _, plan := range domain.PromotionPlans() {
				if plan.Days == days {
					payment, err = u.repo.StartPromotion(ctx, listingID, plan.PriceKopecks, plan.Days*24)
					return err
				}
			}
			return domain.ErrPromotionPlan
		} else {
			payment, err = u.repo.ConfirmPromotion(ctx, listingID, paymentID)
		}
		return err
	})
	return payment, err
}
