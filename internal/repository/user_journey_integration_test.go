package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/csrf"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/delivery"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gateway"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

// journey — клиент полного пути пользователя: все запросы идут через gateway к настоящим
// сервисам search и ads, которые работают с настоящей базой.
type journey struct {
	t       *testing.T
	gateway http.Handler
}

type journeyResponse struct {
	*httptest.ResponseRecorder
}

func (r journeyResponse) json(t *testing.T) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &body), r.Body.String())
	return body
}

func (j *journey) get(path, session string) journeyResponse {
	return j.do(http.MethodGet, path, session, "")
}

// do выполняет запрос; изменяющие запросы получают CSRF-токен, привязанный к сессии или к анонимной cookie.
func (j *journey) do(method, path, session, csrfToken string) journeyResponse {
	j.t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: session})
	} else if csrfToken != "" {
		req.AddCookie(&http.Cookie{Name: "csrf_id", Value: "guest"})
	}
	if csrfToken != "" {
		req.Header.Set("X-CSRF-Token", csrfToken)
	}
	w := httptest.NewRecorder()
	j.gateway.ServeHTTP(w, req)
	return journeyResponse{w}
}

// change выполняет PUT/DELETE с настоящим CSRF-токеном из /api/csrf.
func (j *journey) change(method, path, session string) journeyResponse {
	j.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/csrf", nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "session_id", Value: session})
	} else {
		req.AddCookie(&http.Cookie{Name: "csrf_id", Value: "guest"})
	}
	w := httptest.NewRecorder()
	j.gateway.ServeHTTP(w, req)
	require.Equal(j.t, http.StatusOK, w.Code, w.Body.String())
	var token struct {
		Token string `json:"csrf_token"`
	}
	require.NoError(j.t, json.Unmarshal(w.Body.Bytes(), &token))
	return j.do(method, path, session, token.Token)
}

// newJourneyAds поднимает HTTP-сервис ads с настоящими usecase и репозиториями; репозиторий избранного
// можно подменить, чтобы получить ошибки сервера.
func newJourneyAds(t *testing.T, db *sql.DB, favorites usecase.FavoritesRepository, checker delivery.SessionChecker) *httptest.Server {
	t.Helper()
	listing := usecase.NewListingUsecase(NewListingRepository(db), nil, emptyDirectory{}, NewTransactor(db))
	ads := usecase.NewAdUsecase(NewAdRepository(db))
	router := delivery.NewAdsRouter("", "",
		delivery.NewSessionMiddleware(checker),
		delivery.NewAdHandler(ads),
		delivery.NewListingHandler(listing, false),
		journeyCSRF(),
		nil, nil, nil, nil, nil,
		delivery.NewFavoritesHandler(usecase.NewFavoritesUsecase(favorites)),
		delivery.NewChatHandler(usecase.NewChatUsecase(NewChatRepository(db), emptyDirectory{}, NewTransactor(db))),
		delivery.NewCardEventHandler(usecase.NewCardEventUsecase(NewCardEventRepository(db))),
		usecase.NewPromotionUsecase(NewListingRepository(db), NewTransactor(db)),
	)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

// journeyCSRF — обработчик CSRF с общим ключом: в продакшене auth и ads подписывают токены одним CSRF_SECRET.
func journeyCSRF() *delivery.CSRFHandler {
	return delivery.NewCSRFHandler(csrf.New([]byte("journey-secret"), time.Hour), false)
}

// newJourneyAuth заменяет сервис auth: gateway отправляет ему /api/csrf.
func newJourneyAuth(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/csrf", journeyCSRF().Token)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

type brokenFavorites struct{}

var errJourneyDB = errors.New("connection to db-secret-host refused")

func (brokenFavorites) List(context.Context, int32) ([]domain.Ad, error) { return nil, errJourneyDB }
func (brokenFavorites) Add(context.Context, int32, int32) error          { return errJourneyDB }
func (brokenFavorites) Remove(context.Context, int32, int32) error       { return errJourneyDB }

func TestUserJourneySearchViewFavorites(t *testing.T) {
	f := newSellerFixture(t)
	db := f.pool
	ctx := t.Context()

	adID := f.ad(t, f.bikes, "Горный велосипед Stels", 15000, domain.AdStatusActive, time.Hour)
	_, err := db.ExecContext(ctx, `UPDATE ad SET published_at = now() WHERE id = $1`, adID)
	require.NoError(t, err)
	closedID := f.ad(t, f.bikes, "Закрытый велосипед", 9000, domain.AdStatusClosed, 2*time.Hour)
	draftID := f.ad(t, f.bikes, "Черновик велосипеда", 8000, domain.AdStatusDraft, 3*time.Hour)
	_, err = db.ExecContext(ctx, `UPDATE ad SET published_at = now() WHERE id = $1`, closedID)
	require.NoError(t, err)

	sessions := NewSessionRepository(db)
	for session, user := range map[string]int32{"journey-buyer": f.buyer, "journey-seller": f.seller} {
		require.NoError(t, sessions.Create(ctx, session, user, time.Now().Add(time.Hour)))
	}
	auth := usecase.NewAuthUsecase(NewUserRepository(db), sessions, nil, nil)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	grpcServer := grpc.NewServer()
	adsv1.RegisterAdsServiceServer(grpcServer, delivery.NewAdsGRPCServer(
		usecase.NewAdUsecase(NewAdRepository(db)),
		usecase.NewSellerUsecase(NewSellerRepository(db), emptyDirectory{})))
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	search := httptest.NewServer(delivery.NewSearchRouter("", adsv1.NewAdsServiceClient(conn),
		delivery.NewSessionMiddleware(auth), onlineconf.NewSearchCache("")))
	t.Cleanup(search.Close)
	adsServer := newJourneyAds(t, db, NewFavoritesRepository(db), auth)
	other := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(other.Close)
	authServer := newJourneyAuth(t)
	gw, err := gateway.New(authServer.URL, adsServer.URL, search.URL, other.URL, "")
	require.NoError(t, err)
	j := &journey{t: t, gateway: gw}

	listing := fmt.Sprintf("/api/listings/%d", adID)
	favorite := fmt.Sprintf("/api/favorites/%d", adID)
	views := func(r journeyResponse) float64 {
		t.Helper()
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())
		return r.json(t)["views_count"].(float64)
	}
	favoriteTitles := func(r journeyResponse) []string {
		t.Helper()
		require.Equal(t, http.StatusOK, r.Code, r.Body.String())
		items, ok := r.json(t)["items"].([]any)
		require.True(t, ok, "items must be an array: %s", r.Body.String())
		titles := make([]string, 0, len(items))
		for _, item := range items {
			titles = append(titles, item.(map[string]any)["title"].(string))
		}
		return titles
	}

	t.Run("полный путь покупателя", func(t *testing.T) {
		found := j.get("/api/search?q=велосипед+stels", "journey-buyer")
		require.Equal(t, http.StatusOK, found.Code, found.Body.String())
		page := found.json(t)
		items := page["items"].([]any)
		require.Len(t, items, 1)
		require.EqualValues(t, adID, items[0].(map[string]any)["id"])

		require.Zero(t, views(j.get(listing+"?view=true", "journey-seller")), "просмотр владельца не считается")
		opened := j.get(listing+"?view=true", "journey-buyer")
		require.EqualValues(t, 1, views(opened))
		require.Equal(t, "no-store", opened.Header().Get("Cache-Control"))
		require.EqualValues(t, 1, views(j.get(listing+"?view=true", "journey-buyer")), "повторный просмотр тем же покупателем не считается")

		require.Empty(t, favoriteTitles(j.get("/api/favorites", "journey-buyer")))
		require.Equal(t, http.StatusNoContent, j.change(http.MethodPut, favorite, "journey-buyer").Code)
		require.Equal(t, http.StatusNoContent, j.change(http.MethodPut, favorite, "journey-buyer").Code, "повторное добавление безопасно")
		require.Equal(t, []string{"Горный велосипед Stels"}, favoriteTitles(j.get("/api/favorites", "journey-buyer")))

		owner := j.get(listing, "journey-seller").json(t)
		require.EqualValues(t, 1, owner["activity"].(map[string]any)["favorites"], "владелец видит, что объявление добавили")
		require.Empty(t, favoriteTitles(j.get("/api/favorites", "journey-seller")), "избранное другого пользователя не видно")

		require.Equal(t, http.StatusNoContent, j.change(http.MethodDelete, favorite, "journey-buyer").Code)
		require.Equal(t, http.StatusNoContent, j.change(http.MethodDelete, favorite, "journey-buyer").Code, "повторное удаление безопасно")
		empty := j.get("/api/favorites", "journey-buyer")
		require.JSONEq(t, `{"items":[]}`, empty.Body.String())
		require.EqualValues(t, 0, j.get(listing, "journey-seller").json(t)["activity"].(map[string]any)["favorites"])
	})

	t.Run("гость", func(t *testing.T) {
		before := views(j.get(listing, ""))
		opened := j.get(listing+"?view=true", "")
		require.EqualValues(t, before+1, views(opened), "просмотр гостя считается")
		var visitor *http.Cookie
		for _, c := range opened.Result().Cookies() {
			if c.Name == "visitor_id" {
				visitor = c
			}
		}
		require.NotNil(t, visitor, "gateway передаёт гостю cookie с ID браузера")
		req := httptest.NewRequest(http.MethodGet, listing+"?view=true", nil)
		req.AddCookie(visitor)
		again := httptest.NewRecorder()
		j.gateway.ServeHTTP(again, req)
		require.EqualValues(t, before+1, views(journeyResponse{again}), "повторный просмотр из того же браузера не считается")
		require.Equal(t, http.StatusOK, j.get("/api/search?q=велосипед", "").Code)
		require.Equal(t, http.StatusOK, j.get("/api/listings", "").Code)

		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/api/favorites"},
			{http.MethodPut, favorite},
			{http.MethodDelete, favorite},
		} {
			var r journeyResponse
			if tc.method == http.MethodGet {
				r = j.get(tc.path, "")
			} else {
				r = j.change(tc.method, tc.path, "")
			}
			require.Equal(t, http.StatusUnauthorized, r.Code, tc.method+" "+tc.path)
			require.JSONEq(t, `{"error":"not authenticated"}`, r.Body.String())
		}

		require.Equal(t, http.StatusForbidden, j.do(http.MethodPut, favorite, "", "").Code, "без CSRF-токена запрос отклоняется")
		require.Equal(t, http.StatusUnauthorized, j.get("/api/favorites", "expired-session").Code, "неизвестная сессия")
	})

	t.Run("пустая выдача", func(t *testing.T) {
		nothing := j.get("/api/search?q=телефон", "journey-buyer")
		require.Equal(t, http.StatusOK, nothing.Code, nothing.Body.String())
		page := nothing.json(t)
		require.Empty(t, page["items"])
		require.NotNil(t, page["items"], "пустая выдача — массив, а не null")
		require.EqualValues(t, 0, page["total"])

		require.JSONEq(t, `{"items":[]}`, j.get("/api/favorites", "journey-seller").Body.String())
	})

	t.Run("ошибки клиента", func(t *testing.T) {
		const missing = "/api/favorites/999999"
		r := j.change(http.MethodPut, missing, "journey-buyer")
		require.Equal(t, http.StatusNotFound, r.Code, r.Body.String())
		require.Equal(t, http.StatusNotFound, j.get("/api/listings/999999?view=true", "journey-buyer").Code)
		require.Equal(t, http.StatusNotFound, j.change(http.MethodPut, "/api/favorites/0", "journey-buyer").Code)

		r = j.change(http.MethodPut, fmt.Sprintf("/api/favorites/%d", closedID), "journey-buyer")
		require.Equal(t, http.StatusConflict, r.Code, "закрытое объявление нельзя добавить в избранное")
		require.JSONEq(t, `{"error":"`+domain.ErrListingUnavailable.Error()+`"}`, r.Body.String())
		require.Equal(t, http.StatusNotFound, j.change(http.MethodPut, fmt.Sprintf("/api/favorites/%d", draftID), "journey-buyer").Code,
			"черновик для покупателя не существует")
		require.Equal(t, http.StatusBadRequest, j.get("/api/search?sort=unknown", "journey-buyer").Code)
	})

	t.Run("ошибки сервера", func(t *testing.T) {
		broken := newJourneyAds(t, db, brokenFavorites{}, auth)
		brokenGateway, err := gateway.New(authServer.URL, broken.URL, search.URL, other.URL, "")
		require.NoError(t, err)
		bj := &journey{t: t, gateway: brokenGateway}

		for _, r := range []journeyResponse{
			bj.get("/api/favorites", "journey-buyer"),
			bj.change(http.MethodPut, favorite, "journey-buyer"),
			bj.change(http.MethodDelete, favorite, "journey-buyer"),
		} {
			require.Equal(t, http.StatusInternalServerError, r.Code, r.Body.String())
			require.JSONEq(t, `{"error":"internal error"}`, r.Body.String())
			require.False(t, strings.Contains(r.Body.String(), "db-secret-host"), "детали ошибки не попадают в ответ")
		}
		require.Equal(t, http.StatusOK, bj.get(listing, "").Code, "остальные страницы при этом работают")

		adsServer.Close()
		for _, path := range []string{"/api/favorites", listing + "?view=true"} {
			r := j.get(path, "journey-buyer")
			require.Equal(t, http.StatusBadGateway, r.Code, path)
			require.JSONEq(t, `{"error":"upstream unavailable"}`, r.Body.String())
		}
		grpcServer.Stop()
		r := j.get("/api/search?q=велосипед", "")
		require.Equal(t, http.StatusServiceUnavailable, r.Code, r.Body.String())
		require.JSONEq(t, `{"error":"ads unavailable"}`, r.Body.String())
	})
}
