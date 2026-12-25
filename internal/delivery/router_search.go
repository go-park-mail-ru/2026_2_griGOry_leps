package delivery

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/logger"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/ratelimit"
)

type searchHandler struct {
	ads           adsv1.AdsServiceClient
	sessions      *SessionMiddleware
	settings      *onlineconf.SearchCache
	cookieSecure  bool
	guestSearches *ratelimit.Limiter
}

func NewSearchRouter(frontendOrigin string, ads adsv1.AdsServiceClient, sessions *SessionMiddleware, settings *onlineconf.SearchCache) http.Handler {
	return NewSearchRouterWithSuggestions(frontendOrigin, ads, sessions, settings, nil, false)
}

type TitleSuggester interface {
	Suggest(context.Context, string) ([]string, error)
}

func NewSearchRouterWithSuggestions(
	frontendOrigin string,
	ads adsv1.AdsServiceClient,
	sessions *SessionMiddleware,
	settings *onlineconf.SearchCache,
	titles TitleSuggester,
	cookieSecure bool,
) http.Handler {
	r := newAPIRouter()

	r.HandleFunc("/api/health", func(w http.ResponseWriter, req *http.Request) {
		writeJSON(req.Context(), w, http.StatusOK, stringResponse{
			"status":  "ok",
			"service": "search",
		})
	}).Methods(http.MethodGet)

	search := searchHandler{
		ads:           ads,
		sessions:      sessions,
		settings:      settings,
		cookieSecure:  cookieSecure,
		guestSearches: ratelimit.New(60, time.Minute),
	}
	r.HandleFunc("/api/search", search.published).Methods(http.MethodGet)
	r.HandleFunc("/api/search/map", search.onMap).Methods(http.MethodGet)
	r.HandleFunc("/api/search/settings", search.options).Methods(http.MethodGet)
	r.HandleFunc("/api/search/suggestions", suggestTitles(titles)).Methods(http.MethodGet)

	timed := http.TimeoutHandler(r, requestTimeout, `{"error":"request timeout"}`)
	return requestIDMiddleware(accessLogMiddleware(corsMiddleware(frontendOrigin, jsonContentType(timed))))
}

func (h searchHandler) options(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	snapshot := h.settings.Snapshot()
	enabled, err := h.priceSortEnabled(r, snapshot)
	if err != nil {
		writeSessionError(w, r, err)
		return
	}
	response := searchSettingsJSON{
		PriceSortEnabled:  enabled,
		SearchButtonColor: snapshot.ButtonColor(),
	}
	if snapshot.MaxQueryLength > 0 {
		response.MaxQueryLength = &snapshot.MaxQueryLength
	}
	writeJSON(r.Context(), w, http.StatusOK, response)
}

func (h searchHandler) priceSortEnabled(r *http.Request, snapshot onlineconf.SearchSnapshot) (bool, error) {
	if !snapshot.PriceSortDependsOnUser() {
		return snapshot.PriceSortEnabled(0), nil
	}
	userID, err := h.sessions.optionalUserID(r)
	return snapshot.PriceSortEnabled(userID), err
}

func (h searchHandler) published(w http.ResponseWriter, r *http.Request) {
	h.search(w, r, nil)
}

func (h searchHandler) onMap(w http.ResponseWriter, r *http.Request) {
	bounds, err := parseMapBounds(r.URL.Query())
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}
	h.search(w, r, bounds)
}

func (h searchHandler) search(w http.ResponseWriter, r *http.Request, bounds *adsv1.MapBounds) {
	params, err := parseAdListParams(r.URL.RawQuery)
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, err.Error())
		return
	}

	snapshot := h.settings.Snapshot()
	query := strings.TrimSpace(params.Query)
	if snapshot.MaxQueryLength > 0 && int64(utf8.RuneCountInString(query)) > snapshot.MaxQueryLength {
		writeFieldError(r.Context(), w, http.StatusBadRequest, "q", "search query too long")
		return
	}

	priceSort := params.Sort == domain.AdSortPriceAsc ||
		params.Sort == domain.AdSortPriceDesc

	track := bounds == nil && query != "" && params.Offset == 0 && params.Cursor == ""

	if priceSort || track {
		w.Header().Set("Cache-Control", "no-store")
	}

	var id int32
	var sessionErr error

	needsUser := priceSort && snapshot.PriceSortDependsOnUser()

	if track || needsUser {
		id, sessionErr = h.sessions.optionalUserID(r)

		if sessionErr != nil && needsUser {
			writeSessionError(w, r, sessionErr)
			return
		}
	}

	if priceSort && !snapshot.PriceSortEnabled(id) {
		writeError(r.Context(), w, http.StatusForbidden, "price sorting disabled")
		return
	}

	var viewer domain.Viewer

	if track && sessionErr == nil {
		viewer.UserID = id

		if id == 0 {
			if ok, _ := h.guestSearches.Allow(clientIP(r), time.Now()); ok {
				viewer.VisitorID = ensureVisitorID(w, r, h.cookieSecure)
			}
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	ctx = metadata.AppendToOutgoingContext(ctx, "x-request-id", logger.RequestID(ctx))
	result, err := h.ads.SearchPublished(ctx, &adsv1.SearchRequest{
		Bounds:      bounds,
		UserId:      viewer.UserID,
		VisitorId:   viewer.VisitorID,
		Query:       query,
		CategoryId:  params.CategoryID,
		CategoryIds: params.CategoryIDs,
		City:        params.City,
		PriceMin:    params.PriceMin,
		PriceMax:    params.PriceMax,
		HasDelivery: params.HasDelivery,
		Sort:        params.Sort,
		Limit:       int64(params.Limit),
		Offset:      int64(params.Offset),
		Cursor:      params.Cursor,
	})
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			writeError(ctx, w, http.StatusBadRequest, status.Convert(err).Message())
		case codes.Unavailable:
			writeError(ctx, w, http.StatusServiceUnavailable, "ads unavailable")
		case codes.DeadlineExceeded:
			writeError(ctx, w, http.StatusGatewayTimeout, "ads timeout")
		default:
			writeError(ctx, w, http.StatusBadGateway, "ads request failed")
		}
		return
	}

	page := publicAdsJSON{
		Items:      make([]adCardJSON, 0, len(result.Items)),
		Total:      int(result.Total),
		Limit:      int(result.Limit),
		Offset:     int(result.Offset),
		NextCursor: result.NextCursor,
	}

	for _, card := range result.Items {
		item := adResponse(domain.Ad{
			ID:          card.Id,
			Title:       card.Title,
			Price:       card.PriceKopecks,
			IsFree:      card.IsFree,
			ImageURL:    card.ImageUrl,
			City:        card.City,
			HasDelivery: card.HasDelivery,
			CategoryID:  card.CategoryId,
			CreatedAt:   time.UnixMicro(card.PublishedUnixMicros).UTC(),
		})
		item.MapPoint = searchMapPoint(domain.Coordinates{Lat: card.Latitude, Lon: card.Longitude}, card.City)
		page.Items = append(page.Items, item)
	}

	writeJSON(ctx, w, http.StatusOK, page)
}

func suggestTitles(titles TitleSuggester) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		n := utf8.RuneCountInString(q)

		if !utf8.ValidString(q) || n > 200 {
			writeFieldError(r.Context(), w, http.StatusBadRequest, "q", "invalid suggestion query")
			return
		}

		items := []string{}
		if n >= 3 {
			if titles == nil {
				writeError(r.Context(), w, http.StatusServiceUnavailable, "suggestions unavailable")
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			result, err := titles.Suggest(ctx, q)
			if err != nil {
				writeError(r.Context(), w, http.StatusServiceUnavailable, "suggestions unavailable")
				return
			}
			items = append(items, result...)
		}

		writeJSON(r.Context(), w, http.StatusOK, suggestionsResponse{Items: items})
	}
}
