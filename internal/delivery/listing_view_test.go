package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const testVisitorID = "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"

func listingViewRequest(path string, userID int32, visitorID string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = mux.SetURLVars(req, map[string]string{"listing_id": "7"})
	if visitorID != "" {
		req.AddCookie(&http.Cookie{Name: visitorCookieName, Value: visitorID})
	}
	if userID != 0 {
		req = req.WithContext(context.WithValue(req.Context(), userIDKey{}, userID))
	}
	return req
}

func visitorCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == visitorCookieName {
			return c
		}
	}
	return nil
}

func TestListingHandler_Get_GuestViewIssuesVisitorCookie(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cookie string
		secure bool
	}{
		{"без cookie", "", false},
		{"невалидная cookie заменяется", "not-a-uuid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := NewMockListingUsecase(gomock.NewController(t))
			var got domain.Viewer
			mock.EXPECT().View(gomock.Any(), int32(7), gomock.Any()).
				DoAndReturn(func(_ context.Context, _ int32, v domain.Viewer) (domain.Listing, error) {
					got = v
					return testListing(), nil
				})

			rec := httptest.NewRecorder()
			NewListingHandler(mock, tc.secure).Get(rec, listingViewRequest("/api/listings/7?view=true", 0, tc.cookie))

			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			c := visitorCookie(rec)
			require.NotNil(t, c)
			require.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, c.Value)
			require.Equal(t, "/", c.Path)
			require.True(t, c.HttpOnly)
			require.Equal(t, tc.secure, c.Secure)
			require.Equal(t, http.SameSiteLaxMode, c.SameSite)
			require.Equal(t, visitorCookieMaxAge, c.MaxAge)
			require.Equal(t, domain.Viewer{VisitorID: c.Value}, got)
		})
	}
}

func TestListingHandler_Get_GuestViewReusesVisitorCookie(t *testing.T) {
	mock := NewMockListingUsecase(gomock.NewController(t))
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{VisitorID: testVisitorID}).Return(testListing(), nil)

	rec := httptest.NewRecorder()
	NewListingHandler(mock, false).Get(rec, listingViewRequest("/api/listings/7?view=true", 0, testVisitorID))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Nil(t, visitorCookie(rec))
}

func TestListingHandler_Get_UserViewDoesNotUseVisitorCookie(t *testing.T) {
	mock := NewMockListingUsecase(gomock.NewController(t))
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{UserID: 1}).Return(testListing(), nil).Times(2)
	h := NewListingHandler(mock, false)

	for _, cookie := range []string{"", testVisitorID} {
		rec := httptest.NewRecorder()
		h.Get(rec, listingViewRequest("/api/listings/7?view=true", 1, cookie))
		require.Equal(t, http.StatusOK, rec.Code)
		require.Nil(t, visitorCookie(rec))
	}
}

func TestListingHandler_Get_WithoutViewDoesNotIssueCookie(t *testing.T) {
	mock := NewMockListingUsecase(gomock.NewController(t))
	mock.EXPECT().Get(gomock.Any(), int32(7), int32(0)).Return(testListing(), nil)

	rec := httptest.NewRecorder()
	NewListingHandler(mock, false).Get(rec, listingViewRequest("/api/listings/7", 0, ""))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Nil(t, visitorCookie(rec))
	require.Empty(t, rec.Header().Get("Cache-Control"))
}

func TestListingHandler_Get_GuestViewsLimitedPerIP(t *testing.T) {
	mock := NewMockListingUsecase(gomock.NewController(t))
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{VisitorID: testVisitorID}).Return(testListing(), nil).Times(guestViewsPerMinute)
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{}).Return(testListing(), nil)
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{UserID: 1}).Return(testListing(), nil)
	h := NewListingHandler(mock, false)

	for range guestViewsPerMinute + 1 {
		rec := httptest.NewRecorder()
		h.Get(rec, listingViewRequest("/api/listings/7?view=true", 0, testVisitorID))
		require.Equal(t, http.StatusOK, rec.Code)
	}
	// Лимит касается только гостей: вошедший с того же IP по-прежнему считается.
	rec := httptest.NewRecorder()
	h.Get(rec, listingViewRequest("/api/listings/7?view=true", 1, ""))
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestListingHandler_Get_ViewError(t *testing.T) {
	mock := NewMockListingUsecase(gomock.NewController(t))
	mock.EXPECT().View(gomock.Any(), int32(7), domain.Viewer{VisitorID: testVisitorID}).Return(domain.Listing{}, domain.ErrListingNotFound)

	rec := httptest.NewRecorder()
	NewListingHandler(mock, false).Get(rec, listingViewRequest("/api/listings/7?view=true", 0, testVisitorID))

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.JSONEq(t, `{"error":"listing not found"}`, rec.Body.String())
}
