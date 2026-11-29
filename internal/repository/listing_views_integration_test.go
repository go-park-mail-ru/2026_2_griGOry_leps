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
	listing := usecase.NewListingUsecase(NewListingRepository(f.pool), nil, nil)
	ad := usecase.NewAdUsecase(NewAdRepository(f.pool))
	session := delivery.NewSessionMiddleware(auth)
	router := mux.NewRouter()
	router.HandleFunc("/api/listings", delivery.NewAdHandler(ad).List).Methods(http.MethodGet)
	router.Handle("/api/listings/{listing_id:[0-9]+}",
		session.OptionalAuth(http.HandlerFunc(delivery.NewListingHandler(listing).Get))).Methods(http.MethodGet)

	get := func(path, session string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "session_id", Value: session})
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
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
	checkCount(get(viewPath, ""), 0)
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
	var records int
	require.NoError(t, f.pool.QueryRowContext(ctx, "SELECT count(*) FROM views").Scan(&records))
	require.Equal(t, 1, records)
}
