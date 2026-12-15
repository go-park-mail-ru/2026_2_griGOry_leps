package repository

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/delivery"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func TestListingViewsThroughHTTP(t *testing.T) {
	f := newSellerFixture(t)
	ctx := t.Context()
	id := f.ad(t, f.bikes, "Bike", 100, domain.AdStatusActive, 0)
	draftID := f.ad(t, f.bikes, "Draft", 100, domain.AdStatusDraft, 0)
	sessions := NewSessionRepository(f.pool)
	require.NoError(t, sessions.Create(ctx, "view-buyer", f.buyer, time.Now().Add(time.Hour)))
	require.NoError(t, sessions.Create(ctx, "view-seller", f.seller, time.Now().Add(time.Hour)))

	auth := usecase.NewAuthUsecase(NewUserRepository(f.pool), sessions, nil, nil)
	listing := usecase.NewListingUsecase(NewListingRepository(f.pool), nil, emptyDirectory{}, NewTransactor(f.pool))
	ad := usecase.NewAdUsecase(NewAdRepository(f.pool))
	session := delivery.NewSessionMiddleware(auth)
	router := mux.NewRouter()
	router.HandleFunc("/api/listings", delivery.NewAdHandler(ad).List).Methods(http.MethodGet)
	router.Handle("/api/listings/{listing_id:[0-9]+}",
		session.OptionalAuth(http.HandlerFunc(delivery.NewListingHandler(listing, false).Get))).Methods(http.MethodGet)

	getWithCookies := func(path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	get := func(path, session string) *httptest.ResponseRecorder {
		if session == "" {
			return getWithCookies(path)
		}
		return getWithCookies(path, &http.Cookie{Name: "session_id", Value: session})
	}
	checkCount := func(w *httptest.ResponseRecorder, want int64) {
		t.Helper()
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var body struct {
			ViewsCount *int64 `json:"views_count"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.NotNil(t, body.ViewsCount)
		require.Equal(t, want, *body.ViewsCount)
	}

	path := fmt.Sprintf("/api/listings/%d", id)
	viewPath := path + "?view=true"
	require.Equal(t, http.StatusOK, get("/api/listings", "view-buyer").Code)
	checkCount(get(path, "view-buyer"), 0)
	checkCount(get(path, ""), 0)
	checkCount(get(viewPath, "view-seller"), 0)
	require.Equal(t, http.StatusNotFound, get(fmt.Sprintf("/api/listings/%d?view=true", draftID), "view-buyer").Code)

	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			responses <- get(viewPath, "view-buyer")
		}()
	}
	close(start)
	for range 2 {
		w := <-responses
		checkCount(w, 1)
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	}
	checkCount(get(viewPath, "view-buyer"), 1)
	checkCount(get(path, "view-seller"), 1)

	// Гость получает cookie с ID браузера, и повторное открытие из того же браузера не засчитывается.
	guest := getWithCookies(viewPath)
	checkCount(guest, 2)
	var visitor *http.Cookie
	for _, c := range guest.Result().Cookies() {
		if c.Name == "visitor_id" {
			visitor = c
		}
	}
	require.NotNil(t, visitor)
	checkCount(getWithCookies(viewPath, visitor), 2)
	checkCount(getWithCookies(viewPath), 3)

	var records int
	require.NoError(t, f.pool.QueryRowContext(ctx, "SELECT count(*) FROM views").Scan(&records))
	require.Equal(t, 3, records)
	t.Run("статистика карточки доступна только владельцу", func(t *testing.T) {
		adID := f.ad(t, f.bikes, "Городской велосипед", 100, domain.AdStatusActive, 40*24*time.Hour)
		adPath := fmt.Sprintf("/api/listings/%d", adID)

		previous, err := NewUserRepository(f.pool).Create(ctx, "previous@example.org", "hash", "Иван", "+79990000003")
		require.NoError(t, err)
		_, err = f.pool.ExecContext(ctx, `
			INSERT INTO views (ad_id, user_id, is_first, view_at)
			VALUES ($1, $2, true, now() - interval '35 days')`, adID, previous.ID)
		require.NoError(t, err)
		require.NoError(t, NewFavoritesRepository(f.pool).Add(ctx, f.buyer, adID))

		buyer := get(adPath+"?view=true", "view-buyer")
		checkCount(buyer, 2)
		checkCount(get(adPath+"?view=true", "view-buyer"), 2)

		var day string
		require.NoError(t, f.pool.QueryRowContext(ctx, `
			SELECT to_char(view_at AT TIME ZONE 'Europe/Moscow', 'YYYY-MM-DD')
			FROM views WHERE ad_id = $1 AND user_id = $2 AND is_first`, adID, f.buyer).Scan(&day))

		owner := get(adPath, "view-seller")
		checkCount(owner, 2)
		require.Equal(t, "no-store", owner.Header().Get("Cache-Control"))

		var stats map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(owner.Body.Bytes(), &stats))
		require.JSONEq(t, fmt.Sprintf(`[{"date":%q,"count":1}]`, day), string(stats["views_by_day"]))
		require.JSONEq(t, `{"favorites":1,"contacts":0,"carts":0}`, string(stats["activity"]))

		for _, response := range []*httptest.ResponseRecorder{buyer, get(adPath, "")} {
			checkCount(response, 2)

			var public map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &public))
			require.JSONEq(t, "[]", string(public["views_by_day"]))
			require.NotContains(t, public, "activity")
		}
	})
}
