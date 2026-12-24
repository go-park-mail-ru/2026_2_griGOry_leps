package delivery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/onlineconf"
)

func TestSearchMapCity(t *testing.T) {
	require.Equal(t, &mapPointJSON{Lat: 55.9163, Lon: 37.8545, Source: "city", Approximate: true}, searchMapPoint(domain.Coordinates{}, " КОРОЛЁВ "))
	require.Nil(t, searchMapPoint(domain.Coordinates{}, ""))
}

func TestListingLocationJSON(t *testing.T) {
	var req listingRequest
	require.NoError(t, readJSON(strings.NewReader(`{"location":{"lat":0,"lon":-72.6}}`), &req))
	point := req.fields().Location
	require.True(t, point.Set)
	require.True(t, point.Value.Valid())
	data, err := json.Marshal(newListingResponse(domain.Listing{Location: point.Value}))
	require.NoError(t, err)
	require.Contains(t, string(data), `"location":{"lat":0,"lon":-72.6}`)
	require.NoError(t, readJSON(strings.NewReader(`{"location":null}`), &req))
	require.True(t, req.Location.Set && req.Location.Null)
	require.NoError(t, readJSON(strings.NewReader(`{"location":{"lat":null,"lon":0}}`), &req))
	require.False(t, req.Location.Value.Valid())
	require.Error(t, readJSON(strings.NewReader(`{"location":{"lat":"north","lon":1}}`), &req))
	require.Equal(t, "location", listingErrorField(domain.ErrInvalidLocation))
}

func TestSearchMapBounds(t *testing.T) {
	ads := &onlineConfSearchAds{}
	router := NewSearchRouter("", ads, nil, onlineconf.NewSearchCache(""))
	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/search/map?"+query, nil))
		return w
	}
	const world = "min_lat=-90&max_lat=90&min_lon=-180&max_lon=180"
	for _, query := range []string{
		"", "min_lat=1&max_lat=20&min_lon=30", world + "&min_lat=0",
		"min_lat=NaN&max_lat=1&min_lon=0&max_lon=1",
		"min_lat=0&max_lat=Inf&min_lon=0&max_lon=1",
		"min_lat=0&max_lat=0&min_lon=1&max_lon=2",
		"min_lat=-91&max_lat=1&min_lon=0&max_lon=1",
		"min_lat=-1&max_lat=1&min_lon=2&max_lon=1",
		"min_lat=-1&max_lat=1&min_lon=0&max_lon=181",
		"min_lat=abc&max_lat=1&min_lon=0&max_lon=1",
		world + "&category_id=1&category_ids=2",
	} {
		require.Equal(t, http.StatusBadRequest, get(query).Code, query)
	}
	require.Nil(t, ads.lastRequest.Load())
	w := get(world + "&q=bike&limit=5&category_ids=8,9&has_delivery=false")
	require.Equal(t, http.StatusOK, w.Code)
	require.Empty(t, w.Header().Get("Set-Cookie"))
	req := ads.lastRequest.Load()
	require.Empty(t, req.VisitorId)
	require.Equal(t, "bike", req.Query)
	require.Equal(t, int64(5), req.Limit)
	require.Equal(t, []int32{8, 9}, req.CategoryIds)
	require.NotNil(t, req.HasDelivery)
	require.False(t, *req.HasDelivery)
	require.Equal(t, -90.0, req.Bounds.MinLat)
	require.Equal(t, 180.0, req.Bounds.MaxLon)
}

func TestListingLocationPrivacy(t *testing.T) {
	lat, lon, address := 55.83234, 37.41876, "ул. Лесная, д. 17"
	l := domain.Listing{Location: domain.Coordinates{Lat: &lat, Lon: &lon}, Address: &address}
	data, err := json.Marshal(newListingResponse(l))
	require.NoError(t, err)
	require.Contains(t, string(data), `"location":{"lat":55.83,"lon":37.42}`)
	require.Contains(t, string(data), `"location_approximate":true`)
	require.NotContains(t, string(data), address)

	l.IsOwner = true
	data, err = json.Marshal(newListingResponse(l))
	require.NoError(t, err)
	require.Contains(t, string(data), `"location":{"lat":55.83234,"lon":37.41876}`)
	require.Contains(t, string(data), address)
	require.NotContains(t, string(data), "location_approximate")
}
