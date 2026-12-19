package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

type suggestionStub struct {
	queries []string
}

func (s *suggestionStub) Suggest(_ context.Context, q string) ([]string, error) {
	s.queries = append(s.queries, q)
	return []string{"Велосипед горный", "Велосипед шоссейный"}, nil
}

func TestSearchSuggestionsStartAtThreeCharacters(t *testing.T) {
	stub := &suggestionStub{}
	router := NewSearchRouterWithSuggestions("", nil, nil, nil, stub, false)

	request := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/search/suggestions?q=" + url.QueryEscape(query)
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}

	short := request("ве")
	require.Equal(t, http.StatusOK, short.Code)
	require.JSONEq(t, `{"items":[]}`, short.Body.String())
	require.Empty(t, stub.queries, "две буквы не должны вызывать поиск")

	three := request("вел")
	require.Equal(t, http.StatusOK, three.Code)
	require.JSONEq(t, `{"items":["Велосипед горный","Велосипед шоссейный"]}`, three.Body.String())
	require.Equal(t, []string{"вел"}, stub.queries)
}
