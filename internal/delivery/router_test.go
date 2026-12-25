package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gateway"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
)

type testRouter struct {
	http.Handler
	auth   *MockAuthUsecase
	resets *MockPasswordResetUsecase
	ads    *MockAdUsecase
	seller *MockSellerUsecase
	city   *MockCityUsecase

	cardEvents *MockCardEventUsecase
}

func newTestRouter(t *testing.T) *testRouter { return newTestRouterWithUploads(t, "") }

func newTestRouterWithUploads(t *testing.T, dir string) *testRouter {
	t.Helper()
	ctrl := gomock.NewController(t)
	r := &testRouter{
		auth:       NewMockAuthUsecase(ctrl),
		resets:     NewMockPasswordResetUsecase(ctrl),
		ads:        NewMockAdUsecase(ctrl),
		seller:     NewMockSellerUsecase(ctrl),
		city:       NewMockCityUsecase(ctrl),
		cardEvents: NewMockCardEventUsecase(ctrl),
	}
	authRouter := NewAuthRouter("http://front.test", dir, NewAuthHandler(r.auth, false), newCSRFHandler(),
		NewProfileHandler(NewMockProfileUsecase(ctrl)), NewPasswordResetHandler(r.resets),
		NewEmailVerificationHandler(NewMockEmailVerificationUsecase(ctrl)), NewCityHandler(r.city))
	adsRouter := NewAdsRouter(
		"http://front.test", dir, NewSessionMiddleware(r.auth), NewAdHandler(r.ads),
		NewListingHandler(NewMockListingUsecase(ctrl), false), newCSRFHandler(),
		NewCartHandler(NewMockCartUsecase(ctrl)),
		NewAddressHandler(NewMockAddressUsecase(ctrl)),
		NewSellerHandler(r.seller),
		NewOrderHandler(NewMockOrderUsecase(ctrl), "http://api.test", "http://front.test"),
		NewModerationHandler(nil),
		NewFavoritesHandler(NewMockFavoritesUsecase(ctrl)),
		NewChatHandler(nil),
		NewCardEventHandler(r.cardEvents),
		nil,
	)
	searchRouter := NewSearchRouter("http://front.test", nil, NewSessionMiddleware(r.auth), onlineconf.NewSearchCache(""))
	r.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case gateway.IsAuthPath(req.URL.Path):
			authRouter.ServeHTTP(w, req)
		case gateway.IsSearchPath(req.URL.Path):
			searchRouter.ServeHTTP(w, req)
		default:
			adsRouter.ServeHTTP(w, req)
		}
	})
	return r
}

func TestRouter_SetsRequestIDHeader(t *testing.T) {
	buf := captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	id := rec.Header().Get(requestIDHeader)
	require.Regexp(t, generatedID, id)
	require.Equal(t, id, accessRecord(t, buf)["request_id"])
}

func TestRouter_PreflightHasRequestID(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/api/login", nil))

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.NotEmpty(t, rec.Header().Get(requestIDHeader))
}

func TestRouter_CORSAllowsAndExposesRequestID(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), requestIDHeader)
	require.Equal(t, requestIDHeader+", Retry-After", rec.Header().Get("Access-Control-Expose-Headers"))
}

func TestRouter_PanicLoggedWith500(t *testing.T) {
	buf := captureLogs(t)
	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	req.Header.Set(requestIDHeader, "panic-req")
	rec := httptest.NewRecorder()

	router := newTestRouter(t)
	router.ads.EXPECT().List(gomock.Any(), domain.ListAdsParams{}).DoAndReturn(func(context.Context, domain.ListAdsParams) (domain.AdPage, error) { panic("boom") })
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)

	var panicLogged bool
	for _, record := range logRecords(t, buf) {
		if record["msg"] == "panic recovered" {
			panicLogged = true
			require.Equal(t, "panic-req", record["request_id"])
			require.Equal(t, "string", record["panic_type"])
			require.NotContains(t, buf.String(), "boom")
		}
	}
	require.True(t, panicLogged, buf.String())

	access := accessRecord(t, buf)
	require.EqualValues(t, http.StatusInternalServerError, access["status"])
	require.Equal(t, "panic-req", access["request_id"])
}

func TestRouter_LoginFlowWithCSRF(t *testing.T) {
	captureLogs(t)
	router := newTestRouter(t)
	router.auth.EXPECT().Login(gomock.Any(), "a@b.ru", "Secret123").Return(domain.User{ID: 1}, testSession(), nil)

	tokenRec := httptest.NewRecorder()
	router.ServeHTTP(tokenRec, httptest.NewRequest(http.MethodGet, "/api/csrf", nil))
	require.Equal(t, http.StatusOK, tokenRec.Code)

	var resp map[string]string
	require.NoError(t, json.Unmarshal(tokenRec.Body.Bytes(), &resp))

	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"login":"a@b.ru","password":"Secret123"}`))
	req.Header.Set(csrfHeader, resp["csrf_token"])
	for _, c := range tokenRec.Result().Cookies() {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestRouter_PostWithoutCSRFTokenForbidden(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/logout", nil))

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.JSONEq(t, `{"error":"invalid csrf token"}`, rec.Body.String())
}

func TestRouter_SecurityHeaders(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), csrfHeader)
	require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), idempotencyHeader)
}

func TestRouter_MeRequiresSession(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))

	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRouter_ServesUploads(t *testing.T) {
	captureLogs(t)
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "avatars"), 0o755))
	png := []byte("\x89PNG\r\n\x1a\n")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "avatars", "a.png"), png, 0o644))
	router := newTestRouterWithUploads(t, dir)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/uploads/avatars/a.png", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "image/png", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Header().Get("Cache-Control"), "immutable")
	require.Equal(t, png, rec.Body.Bytes())

	for _, path := range []string{"/uploads/avatars/", "/uploads/avatars/missing.png"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		require.Equal(t, http.StatusNotFound, rec.Code, path)
		require.Empty(t, rec.Header().Get("Cache-Control"), path)
	}
}

func TestRouter_NewRoutesRequireAuth(t *testing.T) {
	captureLogs(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/me/listings"},
		{http.MethodGet, "/api/moderation/listings"},
		{http.MethodGet, "/api/moderation/listings/7"},
		{http.MethodPost, "/api/moderation/listings/7/approve"},
		{http.MethodPost, "/api/moderation/listings/7/reject"},
		{http.MethodGet, "/api/me/addresses"},
		{http.MethodPost, "/api/me/addresses"},
		{http.MethodPatch, "/api/me/addresses/1"},
		{http.MethodDelete, "/api/me/addresses/1"},
		{http.MethodPost, "/api/sellers/5/reports"},
		{http.MethodGet, "/api/cart"},
		{http.MethodPost, "/api/checkout/quote"},
		{http.MethodPost, "/api/orders"},
		{http.MethodGet, "/api/orders/1"},
		{http.MethodPost, "/api/orders/1/payment"},
	} {
		token, tokenRec := fetchCSRFToken(t, newCSRFHandler())
		req := httptest.NewRequest(route.method, route.path, nil)
		req.Header.Set(csrfHeader, token)
		req.AddCookie(responseCookie(tokenRec, csrfCookieName))
		rec := httptest.NewRecorder()

		newTestRouter(t).ServeHTTP(rec, req)

		require.Equal(t, http.StatusUnauthorized, rec.Code, route.path)
		require.Equal(t, "not authenticated", decodeBody(t, rec)["error"], route.path)
	}
}

func TestRouter_PublicSellerAndCityRoutes(t *testing.T) {
	captureLogs(t)
	for _, path := range []string{"/api/sellers/5", "/api/sellers/5/listings", "/api/sellers/5/reviews", "/api/cities?query=Мос"} {
		rec := httptest.NewRecorder()

		router := newTestRouter(t)
		switch path {
		case "/api/sellers/5":
			router.seller.EXPECT().Profile(gomock.Any(), int32(5)).Return(domain.SellerProfile{Seller: domain.Seller{ID: 5}}, nil)
		case "/api/sellers/5/listings":
			router.seller.EXPECT().Listings(gomock.Any(), domain.SellerAdFilter{SellerID: 5}).Return(domain.SellerAdPage{}, nil)
		case "/api/sellers/5/reviews":
			router.seller.EXPECT().Reviews(gomock.Any(), domain.ReviewFilter{SellerID: 5}).Return(domain.ReviewPage{}, nil)
		default:
			router.city.EXPECT().Search(gomock.Any(), "Мос").Return([]domain.City{}, nil)
		}
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		require.Equal(t, http.StatusOK, rec.Code, path)
	}

	rec := httptest.NewRecorder()
	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sellers/abc", nil))
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestRouter_AddressIDMustBeNumeric(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/me/addresses/abc", nil))

	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestFavoritesListRequiresAuth(t *testing.T) {
	router := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/favorites", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRouterResetTokenOnlyInPOSTBody(t *testing.T) {
	logs := captureLogs(t)
	router := newTestRouter(t)
	const path = "/api/password/reset/check"
	const body = `{"token":"private-reset"}`
	for _, tc := range []struct {
		method, target string
		status         int
	}{
		{http.MethodGet, "/api/password/reset?token=private-reset", http.StatusMethodNotAllowed},
		{http.MethodGet, path + "?token=private-reset", http.StatusMethodNotAllowed},
		{http.MethodPost, path, http.StatusForbidden},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.target, strings.NewReader(body)))
		require.Equal(t, tc.status, rec.Code)
	}
	csrf := httptest.NewRecorder()
	router.ServeHTTP(csrf, httptest.NewRequest(http.MethodGet, "/api/csrf", nil))
	var tokens map[string]string
	require.NoError(t, json.Unmarshal(csrf.Body.Bytes(), &tokens))
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(csrfHeader, tokens["csrf_token"])
	for _, cookie := range csrf.Result().Cookies() {
		req.AddCookie(cookie)
	}
	router.resets.EXPECT().CheckToken(gomock.Any(), "private-reset").Return("private-user@example.test", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.NotContains(t, logs.String(), "private-")
}
