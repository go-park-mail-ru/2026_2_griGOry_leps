package delivery

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/mailru/easyjson/jlexer"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type orderReviewRequest struct {
	ListingID int32
	Rating    int
	Text      string
}

func (req *orderReviewRequest) UnmarshalEasyJSON(l *jlexer.Lexer) {
	readFields(l, func(key string) {
		switch key {
		case "listing_id":
			req.ListingID = l.Int32()
		case "rating":
			req.Rating = l.Int()
		case "text":
			req.Text = l.String()
		default:
			l.SkipRecursive()
		}
	})
}

func (h *SellerHandler) OrderReviews(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := orderID(r)
	if !ok {
		writeError(r.Context(), w, http.StatusNotFound, domain.ErrOrderNotFound.Error())
		return
	}

	listings, err := h.sellers.ReviewedOrderListings(r.Context(), userIDFromContext(r.Context()), id)
	if err != nil {
		writeOrderReviewError(w, r, err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, listingIDsRequest{ListingIDs: listings})
}

func (h *SellerHandler) CreateReview(w http.ResponseWriter, r *http.Request) {
	id, ok := orderID(r)
	if !ok {
		writeError(r.Context(), w, http.StatusNotFound, domain.ErrOrderNotFound.Error())
		return
	}
	var req orderReviewRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}

	err := h.sellers.CreateOrderReview(r.Context(), domain.OrderReview{
		OrderID: id, BuyerID: userIDFromContext(r.Context()),
		ListingID: req.ListingID, Rating: req.Rating, Text: req.Text,
	})
	if err != nil {
		writeOrderReviewError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeOrderReviewError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrOrderNotFound):
		writeError(r.Context(), w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrReviewAlreadyExists):
		writeError(r.Context(), w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrInvalidReviewListing):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "listing_id", err.Error())
	case errors.Is(err, domain.ErrInvalidReviewRating):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "rating", err.Error())
	case errors.Is(err, domain.ErrInvalidReviewText):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "text", err.Error())
	default:
		slog.ErrorContext(r.Context(), "order review", "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
	}
}
