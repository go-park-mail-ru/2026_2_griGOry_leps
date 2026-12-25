package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const cardEventsPath = "/api/analytics/card-events"

const validCardEventsBody = `{
	"session_id": "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
	"pointer": "mouse",
	"events": [
		{"type": "impression", "listing_id": 42, "source": "home", "at": "2026-12-15T10:00:00.000Z"},
		{"type": "click", "listing_id": 7, "source": "search", "at": "2026-12-15T13:00:01+03:00", "extra": true}
	],
	"version": 2
}`

func serveCardEvents(t *testing.T, uc CardEventUsecase, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewCardEventHandler(uc).Record(rec, httptest.NewRequest(http.MethodPost, cardEventsPath, strings.NewReader(body)))
	return rec
}

func TestCardEventHandler_Record_Saves(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockCardEventUsecase(ctrl)
	uc.EXPECT().Record(gomock.Any(), domain.CardEventBatch{
		SessionID: "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
		Pointer:   "mouse",
		Events: []domain.CardEvent{
			{Type: "impression", Source: "home", ListingID: 42, At: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)},
			{Type: "click", Source: "search", ListingID: 7, At: time.Date(2026, 12, 15, 10, 0, 1, 0, time.UTC)},
		},
	}).DoAndReturn(func(_ context.Context, batch domain.CardEventBatch) error {
		require.True(t, batch.Events[1].At.Equal(time.Date(2026, 12, 15, 10, 0, 1, 0, time.UTC)))
		return nil
	})

	rec := serveCardEvents(t, uc, validCardEventsBody)

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.Empty(t, rec.Body.String())
}

func TestCardEventHandler_Record_PassesUTM(t *testing.T) {
	uc := NewMockCardEventUsecase(gomock.NewController(t))
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, batch domain.CardEventBatch) error {
		require.Equal(t, domain.UTM{Source: "yandex", Medium: "cpc", Campaign: "winter"}, batch.UTM)
		return nil
	})
	body := strings.Replace(validCardEventsBody, `"pointer": "mouse",`,
		`"pointer": "mouse", "utm_source": "yandex", "utm_medium": "cpc", "utm_campaign": "winter",`, 1)

	rec := serveCardEvents(t, uc, body)

	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestCardEventHandler_Record_RejectsMalformedBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"пустое тело", ``},
		{"не JSON", `events`},
		{"лишние данные после JSON", `{"events":[]} {}`},
		{"неверное время", strings.Replace(validCardEventsBody, "2026-12-15T10:00:00.000Z", "15.12.2026", 1)},
		{"время без зоны", strings.Replace(validCardEventsBody, "2026-12-15T10:00:00.000Z", "2026-12-15T10:00:00", 1)},
		{"дробный listing_id", strings.Replace(validCardEventsBody, `"listing_id": 42`, `"listing_id": 4.2`, 1)},
		{"listing_id больше int32", strings.Replace(validCardEventsBody, `"listing_id": 42`, `"listing_id": 4294967296`, 1)},
		{"utm_source не строка", strings.Replace(validCardEventsBody, `"pointer": "mouse",`, `"pointer": "mouse", "utm_source": 1,`, 1)},
		{"тело больше 16 КБ", `{"session_id":"` + strings.Repeat("a", 16<<10) + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := serveCardEvents(t, NewMockCardEventUsecase(gomock.NewController(t)), tc.body)

			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.JSONEq(t, `{"error":"invalid card events"}`, rec.Body.String())
		})
	}
}

func TestCardEventHandler_Record_MapsValidationError(t *testing.T) {
	uc := NewMockCardEventUsecase(gomock.NewController(t))
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).Return(domain.ErrInvalidCardEvents)

	rec := serveCardEvents(t, uc, `{"session_id":"x","pointer":"pen","events":null}`)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.JSONEq(t, `{"error":"invalid card events"}`, rec.Body.String())
}

func TestCardEventHandler_Record_LogsInternalError(t *testing.T) {
	buf := captureLogs(t)
	uc := NewMockCardEventUsecase(gomock.NewController(t))
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).Return(errors.New("record card events: db down"))

	rec := serveCardEvents(t, uc, validCardEventsBody)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.JSONEq(t, `{"error":"internal error"}`, rec.Body.String())
	require.Contains(t, buf.String(), "record card events")
	require.Contains(t, buf.String(), `"err_type"`)
	require.NotContains(t, buf.String(), "db down")
}

func TestCardEventHandler_Record_SkipsLogOnCanceled(t *testing.T) {
	buf := captureLogs(t)
	uc := NewMockCardEventUsecase(gomock.NewController(t))
	ctx, cancel := context.WithCancel(context.Background())
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, domain.CardEventBatch) error {
		cancel()
		return context.Canceled
	})
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, cardEventsPath, strings.NewReader(validCardEventsBody))

	NewCardEventHandler(uc).Record(httptest.NewRecorder(), req)

	require.NotContains(t, buf.String(), `"level":"ERROR"`)
}

func cardEventsCount(t *testing.T, labels prometheus.Labels) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != "goget_card_events_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			matched := 0
			for _, label := range metric.GetLabel() {
				if labels[label.GetName()] == label.GetValue() {
					matched++
				}
			}
			if matched == len(labels) {
				return metric.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func TestCardEventHandler_Record_CountsEvents(t *testing.T) {
	impressions := prometheus.Labels{"type": "impression", "source": "home", "pointer": "mouse"}
	clicks := prometheus.Labels{"type": "click", "source": "search", "pointer": "mouse"}
	impressionsBefore, clicksBefore := cardEventsCount(t, impressions), cardEventsCount(t, clicks)
	uc := NewMockCardEventUsecase(gomock.NewController(t))
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).Return(nil)
	uc.EXPECT().Record(gomock.Any(), gomock.Any()).Return(domain.ErrInvalidCardEvents)

	require.Equal(t, http.StatusNoContent, serveCardEvents(t, uc, validCardEventsBody).Code)
	require.Equal(t, http.StatusBadRequest, serveCardEvents(t, uc, validCardEventsBody).Code)

	require.Equal(t, impressionsBefore+1, cardEventsCount(t, impressions))
	require.Equal(t, clicksBefore+1, cardEventsCount(t, clicks))
}

func newCardEventsRequest(t *testing.T, router http.Handler) *http.Request {
	t.Helper()
	tokenRec := httptest.NewRecorder()
	router.ServeHTTP(tokenRec, httptest.NewRequest(http.MethodGet, "/api/csrf", nil))
	require.Equal(t, http.StatusOK, tokenRec.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(tokenRec.Body.Bytes(), &resp))

	req := httptest.NewRequest(http.MethodPost, cardEventsPath, strings.NewReader(validCardEventsBody))
	req.Header.Set(csrfHeader, resp["csrf_token"])
	for _, c := range tokenRec.Result().Cookies() {
		req.AddCookie(c)
	}
	return req
}

func TestRouter_CardEventsAcceptGuestWithCSRF(t *testing.T) {
	captureLogs(t)
	router := newTestRouter(t)
	router.cardEvents.EXPECT().Record(gomock.Any(), gomock.Any()).Return(nil)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newCardEventsRequest(t, router))

	require.Equal(t, http.StatusNoContent, rec.Code)
}

func TestRouter_CardEventsRequireCSRF(t *testing.T) {
	captureLogs(t)
	rec := httptest.NewRecorder()

	newTestRouter(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, cardEventsPath, strings.NewReader(validCardEventsBody)))

	require.Equal(t, http.StatusForbidden, rec.Code)
	require.JSONEq(t, `{"error":"invalid csrf token"}`, rec.Body.String())
}

func TestRouter_CardEventsRateLimited(t *testing.T) {
	captureLogs(t)
	router := newTestRouter(t)
	router.cardEvents.EXPECT().Record(gomock.Any(), gomock.Any()).Return(nil).Times(300)

	for range 300 {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, newCardEventsRequest(t, router))
		require.Equal(t, http.StatusNoContent, rec.Code)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newCardEventsRequest(t, router))

	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
}
