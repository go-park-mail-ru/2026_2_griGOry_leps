package delivery

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type AdHandler struct {
	ads AdUsecase
}

func NewAdHandler(ads AdUsecase) *AdHandler {
	return &AdHandler{ads: ads}
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func adResponse(ad domain.Ad) adCardJSON {
	card := adCardJSON{
		ID:          ad.ID,
		Title:       ad.Title,
		IsFree:      ad.IsFree,
		ImageURL:    nullable(domain.ListingPhotoThumbnailURL(ad.ImageURL)),
		City:        ad.City,
		HasDelivery: ad.HasDelivery,
		CategoryID:  ad.CategoryID,
		CreatedAt:   ad.CreatedAt,
	}
	if ad.Price != nil {
		card.Price = priceString(*ad.Price)
	}
	return card
}

func (h *AdHandler) List(w http.ResponseWriter, r *http.Request) {
	params, err := parseAdListParams(r.URL.RawQuery)
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Cache-Control", "private, no-store")

	if params.Query == "" {
		if id := userIDFromContext(r.Context()); id != 0 {
			params.Viewer.UserID = id
		} else {
			params.Viewer.VisitorID = visitorIDFromCookie(r)
		}
	}
	page, err := h.ads.List(r.Context(), params)
	if err != nil {
		if invalidAdListParams(err) {
			writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		} else {
			slog.ErrorContext(r.Context(), "list ads", "err", err)
			writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response := publicAdPageResponse(page)
	if viewerID := userIDFromContext(r.Context()); viewerID != 0 {
		for i, ad := range page.Items {
			response.Items[i].Promoted = ad.Promoted && ad.UserID == viewerID
		}
	}
	writeJSON(r.Context(), w, http.StatusOK, response)
}

func parseAdListParams(rawQuery string) (domain.ListAdsParams, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return domain.ListAdsParams{}, errors.New("invalid query parameters")
	}
	for _, name := range []string{"q", "city", "price_min", "price_max", "sort", "cursor"} {
		if !validAdListText(q.Get(name)) {
			return domain.ListAdsParams{}, fmt.Errorf("invalid %s", name)
		}
	}
	params := domain.ListAdsParams{
		Query:    q.Get("q"),
		City:     q.Get("city"),
		PriceMin: q.Get("price_min"),
		PriceMax: q.Get("price_max"),
		Sort:     q.Get("sort"),
		Cursor:   q.Get("cursor"),
	}

	categoryID, err := intParam(q, "category_id", 1)
	if err != nil || categoryID > math.MaxInt32 {
		return domain.ListAdsParams{}, errors.New("invalid category_id")
	}
	params.CategoryID = int32(categoryID)
	if q.Has("category_ids") {
		if q.Has("category_id") {
			return domain.ListAdsParams{}, errors.New("use either category_id or category_ids")
		}

		seen := make(map[int32]bool)
		for _, raw := range q["category_ids"] {
			for _, part := range strings.Split(raw, ",") {
				n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 32)
				if err != nil || n <= 0 {
					return domain.ListAdsParams{}, errors.New("invalid category_ids")
				}

				id := int32(n)
				if !seen[id] {
					params.CategoryIDs = append(params.CategoryIDs, id)
					seen[id] = true
				}
			}
		}
	}

	if params.Limit, err = intParam(q, "limit", 1); err != nil {
		return domain.ListAdsParams{}, err
	}
	if params.Offset, err = intParam(q, "offset", 0); err != nil {
		return domain.ListAdsParams{}, err
	}

	if v := q.Get("has_delivery"); v != "" {
		delivery, err := strconv.ParseBool(v)
		if err != nil {
			return domain.ListAdsParams{}, errors.New("invalid has_delivery")
		}
		params.HasDelivery = &delivery
	}
	return params, nil
}

func adCards(ads []domain.Ad) []adCardJSON {
	items := make([]adCardJSON, 0, len(ads))
	for _, ad := range ads {
		items = append(items, adResponse(ad))
	}
	return items
}

func validAdListText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func invalidAdListParams(err error) bool {
	return errors.Is(err, domain.ErrInvalidPrice) || errors.Is(err, domain.ErrInvalidPriceRange) ||
		errors.Is(err, domain.ErrInvalidCursor) || errors.Is(err, domain.ErrInvalidSort)
}

func publicAdPageResponse(page domain.AdPage) publicAdsJSON {
	return publicAdsJSON{
		Items:      adCards(page.Items),
		Total:      page.Total,
		Limit:      page.Limit,
		Offset:     page.Offset,
		NextCursor: page.NextCursor,
	}
}

func myAdResponse(ad domain.Ad) myAdCardJSON {
	return myAdCardJSON{
		adCardJSON:      adResponse(ad),
		Status:          ad.Status,
		CloseReason:     nullable(ad.CloseReason),
		RejectionReason: nullable(ad.RejectionReason),
		UpdatedAt:       ad.UpdatedAt,
		ViewsCount:      ad.ViewsCount,
	}
}

func (h *AdHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := domain.MyAdFilter{UserID: userIDFromContext(r.Context()), Status: q.Get("status")}

	var err error
	if f.Limit, err = intParam(q, "limit", 1); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}
	if f.Offset, err = intParam(q, "offset", 0); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}

	page, err := h.ads.ListMine(r.Context(), f)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidStatus) {
			writeError(r.Context(), w, http.StatusBadRequest, err.Error())
			return
		}
		slog.ErrorContext(r.Context(), "list my ads", "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
		return
	}

	items := make([]myAdCardJSON, 0, len(page.Items))
	for _, ad := range page.Items {
		items = append(items, myAdResponse(ad))
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(r.Context(), w, http.StatusOK, myAdsJSON{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
		Counts: page.Counts,
	})
}

func intParam(q url.Values, name string, minValue int) (int, error) {
	v := q.Get(name)
	if v == "" {
		return 0, nil
	}

	n, err := strconv.Atoi(v)
	if err != nil || n < minValue {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return n, nil
}
