package delivery

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func TestSearchMapCity(t *testing.T) {
	require.Equal(t, &mapPointJSON{Lat: 55.9163, Lon: 37.8545, Source: "city"}, searchMapPoint(domain.Coordinates{}, " КОРОЛЁВ "))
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
