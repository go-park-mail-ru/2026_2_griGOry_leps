package delivery

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type SellerHandler struct {
	sellers SellerUsecase
}

func NewSellerHandler(sellers SellerUsecase) *SellerHandler {
	return &SellerHandler{sellers: sellers}
}

//easyjson:json
type sellerProfileResponse struct {
	sellerShortResponse
	Location            string `json:"location"`
	PhoneVerified       bool   `json:"phone_verified"`
	CompletedSalesCount int    `json:"completed_sales_count"`
	ActiveListingsCount int    `json:"active_listings_count"`
}

func newSellerProfileResponse(s domain.SellerProfile) sellerProfileResponse {
	return sellerProfileResponse{
		sellerShortResponse: newSellerShortResponse(s.Seller),
		Location:            s.Location,
		PhoneVerified:       s.PhoneVerified,
		CompletedSalesCount: s.CompletedSalesCount,
		ActiveListingsCount: s.ActiveListingsCount,
	}
}

func reviewResponse(rv domain.Review) reviewJSON {
	photos := rv.Photos
	if photos == nil {
		photos = []string{}
	}

	return reviewJSON{
		ID: rv.ID,
		Author: reviewAuthorJSON{
			ID:        rv.Author.ID,
			FirstName: rv.Author.FirstName,
			AvatarURL: optionalAvatarURL(rv.Author.Avatar),
		},
		Rating:       rv.Rating,
		Text:         rv.Text,
		ListingTitle: nullable(rv.ListingTitle),
		Photos:       photos,
		CreatedAt:    rv.CreatedAt,
	}
}

func sellerID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)["seller_id"], 10, 32)
	ok := err == nil && id > 0
	if !ok {
		writeError(r.Context(), w, http.StatusNotFound, domain.ErrSellerNotFound.Error())
	}
	return int32(id), ok
}

func writeSellerError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if writeUsersError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, domain.ErrSellerNotFound):
		writeError(r.Context(), w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrInvalidSort):
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
	default:
		slog.ErrorContext(r.Context(), action, "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
	}
}

func (h *SellerHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := sellerID(w, r)
	if !ok {
		return
	}

	seller, err := h.sellers.Profile(r.Context(), id)
	if err != nil {
		writeSellerError(w, r, "get seller", err)
		return
	}
	writeJSON(r.Context(), w, http.StatusOK, newSellerProfileResponse(seller))
}

func (h *SellerHandler) Listings(w http.ResponseWriter, r *http.Request) {
	id, ok := sellerID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	f := domain.SellerAdFilter{SellerID: id, Sort: q.Get("sort")}

	categoryID, err := intParam(q, "category_id", 1)
	if err != nil || categoryID > math.MaxInt32 {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid category_id")
		return
	}
	f.CategoryID = int32(categoryID)

	if f.Limit, err = intParam(q, "limit", 1); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}
	if f.Offset, err = intParam(q, "offset", 0); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}

	page, err := h.sellers.Listings(r.Context(), f)
	if err != nil {
		writeSellerError(w, r, "list seller ads", err)
		return
	}

	categories := make([]sellerCategoryJSON, 0, len(page.Categories))
	for _, c := range page.Categories {
		categories = append(categories, sellerCategoryJSON{
			ID:    c.ID,
			Name:  c.Name,
			Count: c.Count,
		})
	}

	writeJSON(r.Context(), w, http.StatusOK, sellerAdsJSON{
		Items:      adCards(page.Items),
		Total:      page.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		Categories: categories,
	})
}

func (h *SellerHandler) Reviews(w http.ResponseWriter, r *http.Request) {
	id, ok := sellerID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	f := domain.ReviewFilter{SellerID: id, Sort: q.Get("sort")}

	var err error
	if v := q.Get("with_photos"); v != "" {
		if f.WithPhotos, err = strconv.ParseBool(v); err != nil {
			writeError(r.Context(), w, http.StatusBadRequest, "invalid with_photos")
			return
		}
	}
	if f.Limit, err = intParam(q, "limit", 1); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}
	if f.Offset, err = intParam(q, "offset", 0); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}

	page, err := h.sellers.Reviews(r.Context(), f)
	if err != nil {
		writeSellerError(w, r, "list seller reviews", err)
		return
	}

	items := make([]reviewJSON, 0, len(page.Items))
	for _, rv := range page.Items {
		items = append(items, reviewResponse(rv))
	}
	distribution := make(map[string]int, 5)
	for stars := 1; stars <= 5; stars++ {
		distribution[strconv.Itoa(stars)] = page.Distribution[stars]
	}

	writeJSON(r.Context(), w, http.StatusOK, reviewsJSON{
		Items:        items,
		Total:        page.Total,
		Limit:        page.Limit,
		Offset:       page.Offset,
		Rating:       page.Rating,
		Distribution: distribution,
	})
}

//easyjson:json
type reportSellerRequest struct {
	Reason  string `json:"reason"`
	Comment string `json:"comment"`
}

func (h *SellerHandler) Report(w http.ResponseWriter, r *http.Request) {
	id, ok := sellerID(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var req reportSellerRequest
	if err := readJSON(r.Body, &req); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.sellers.Report(r.Context(), domain.SellerReport{
		SellerID:   id,
		ReporterID: userIDFromContext(r.Context()),
		Reason:     req.Reason,
		Comment:    req.Comment,
	})
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, domain.ErrInvalidReportReason):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "reason", err.Error())
	case errors.Is(err, domain.ErrReportCommentTooLong):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "comment", err.Error())
	case errors.Is(err, domain.ErrSelfReport):
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
	default:
		writeSellerError(w, r, "report seller", err)
	}
}
