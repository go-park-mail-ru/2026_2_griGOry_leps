package delivery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mailru/easyjson/jwriter"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/logger"
)

func TestWriteJSON_EncodeErrorLoggedWithRequestID(t *testing.T) {
	buf := captureLogs(t)
	ctx := logger.WithRequestID(context.Background(), "resp-1")

	writeJSON(ctx, httptest.NewRecorder(), http.StatusOK, brokenJSON{})

	records := logRecords(t, buf)
	require.Len(t, records, 1)
	require.Equal(t, "write json response", records[0]["msg"])
	require.Equal(t, "resp-1", records[0]["request_id"])
}

type brokenJSON struct{}

func (brokenJSON) MarshalEasyJSON(w *jwriter.Writer) { w.Error = errors.New("encode error") }

func TestErrorResponseContract(t *testing.T) {
	rec := httptest.NewRecorder()
	writeFieldError(context.Background(), rec, http.StatusBadRequest, "email", "invalid email")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.JSONEq(t, `{"error":"invalid email","field":"email"}`, rec.Body.String())
}

func TestListingRequestNullPrice(t *testing.T) {
	for _, tc := range []struct {
		body      string
		set, null bool
		value     string
	}{
		{`{}`, false, false, ""},
		{`{"price":null}`, true, true, ""},
		{`{"price":"0.00"}`, true, false, "0.00"},
	} {
		var req listingRequest
		require.NoError(t, readJSON(strings.NewReader(tc.body), &req))
		require.Equal(t, tc.set, req.Price.Set)
		require.Equal(t, tc.null, req.Price.Null)
		require.Equal(t, tc.value, req.Price.Value)
	}
}

func TestOnlineconfPatchJSON(t *testing.T) {
	var req entryPatchRequest
	require.NoError(t, readSingleJSON(strings.NewReader(`{"scope":null,"value":false}`), &req))
	require.Nil(t, req.Name)
	require.Equal(t, "null", string(req.Scope))
	require.Equal(t, "false", string(req.Value))
	_, err := patchString(req.Scope)
	require.Error(t, err)
	require.Error(t, readSingleJSON(strings.NewReader(`{"extra":1}`), &req))
	require.Error(t, readSingleJSON(strings.NewReader(`{} {}`), &req))
}
