package delivery

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestFavoritesInternalError(t *testing.T) {
	failure := errors.New("pq: connection to db-secret-host refused")

	tests := []struct {
		name   string
		method string
		call   func(*FavoritesHandler, http.ResponseWriter, *http.Request)
		expect func(*MockFavoritesUsecase)
	}{
		{"список", http.MethodGet, (*FavoritesHandler).List, func(m *MockFavoritesUsecase) {
			m.EXPECT().List(gomock.Any(), int32(7)).Return(nil, failure)
		}},
		{"добавление", http.MethodPut, (*FavoritesHandler).Add, func(m *MockFavoritesUsecase) {
			m.EXPECT().Add(gomock.Any(), int32(7), int32(42)).Return(failure)
		}},
		{"удаление", http.MethodDelete, (*FavoritesHandler).Remove, func(m *MockFavoritesUsecase) {
			m.EXPECT().Remove(gomock.Any(), int32(7), int32(42)).Return(failure)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			favorites := NewMockFavoritesUsecase(gomock.NewController(t))
			tc.expect(favorites)
			req := withAuth(httptest.NewRequest(tc.method, "/api/favorites/42", nil))
			req = mux.SetURLVars(req, map[string]string{"listing_id": "42"})
			rec := httptest.NewRecorder()

			tc.call(NewFavoritesHandler(favorites), rec, req)

			require.Equal(t, http.StatusInternalServerError, rec.Code)
			require.JSONEq(t, `{"error":"internal error"}`, rec.Body.String())
		})
	}
}

func TestFavoritesInvalidListingID(t *testing.T) {
	for _, id := range []string{"0", "-1", "abc", "99999999999"} {
		for _, call := range []func(*FavoritesHandler, http.ResponseWriter, *http.Request){(*FavoritesHandler).Add, (*FavoritesHandler).Remove} {
			favorites := NewMockFavoritesUsecase(gomock.NewController(t))
			req := withAuth(httptest.NewRequest(http.MethodPut, "/api/favorites/"+id, nil))
			req = mux.SetURLVars(req, map[string]string{"listing_id": id})
			rec := httptest.NewRecorder()

			call(NewFavoritesHandler(favorites), rec, req)

			require.Equal(t, http.StatusNotFound, rec.Code, id)
		}
	}
}
