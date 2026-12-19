package delivery

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type PromotionUsecase interface {
	Payment(context.Context, int32, int32, int64, int) (domain.PromotionPayment, error)
}

func promotionPlans(w http.ResponseWriter, r *http.Request) {
	writeJSON(r.Context(), w, http.StatusOK, promotionPlansResponse(domain.PromotionPlans()))
}

func promotionPayment(uc PromotionUsecase) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		id, ok := listingID(r)
		if !ok {
			writeListingError(w, r, "promotion", domain.ErrListingNotFound)
			return
		}
		var paymentID int64
		days := 7
		if raw, confirm := mux.Vars(r)["payment_id"]; confirm {
			var err error
			paymentID, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || paymentID <= 0 {
				writeError(ctx, w, http.StatusNotFound, domain.ErrPromotionPaymentNotFound.Error())
				return
			}
		} else if values, ok := r.URL.Query()["days"]; ok {
			n, err := strconv.Atoi(values[0])
			if err != nil || len(values) != 1 {
				writeError(ctx, w, http.StatusBadRequest, domain.ErrPromotionPlan.Error())
				return
			}
			days = n
		}
		payment, err := uc.Payment(ctx, userIDFromContext(ctx), id, paymentID, days)
		switch {
		case errors.Is(err, domain.ErrPromotionPlan):
			writeError(ctx, w, http.StatusBadRequest, err.Error())
		case errors.Is(err, domain.ErrPromotionActive):
			writeError(ctx, w, http.StatusConflict, err.Error())
		case errors.Is(err, domain.ErrPromotionPaymentNotFound):
			writeError(ctx, w, http.StatusNotFound, err.Error())
		case err != nil:
			writeListingError(w, r, "promotion", err)
		default:
			writeJSON(ctx, w, http.StatusOK, promotionPaymentResponse(payment))
		}
	}
}
