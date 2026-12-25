package delivery

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	adsv1 "github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gen/ads/v1"
)

func parseMapBounds(q url.Values) (*adsv1.MapBounds, error) {
	var b domain.MapBounds
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{"min_lat", &b.MinLat}, {"max_lat", &b.MaxLat},
		{"min_lon", &b.MinLon}, {"max_lon", &b.MaxLon},
	} {
		values := q[field.name]
		if len(values) != 1 {
			return nil, fmt.Errorf("expected one %s", field.name)
		}
		number, err := strconv.ParseFloat(values[0], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid %s", field.name)
		}
		*field.value = number
	}
	if !b.Valid() {
		return nil, errors.New("invalid map bounds")
	}
	return &adsv1.MapBounds{
		MinLat: b.MinLat, MaxLat: b.MaxLat, MinLon: b.MinLon, MaxLon: b.MaxLon,
	}, nil
}

type mapPointJSON struct {
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Source      string  `json:"source"`
	Approximate bool    `json:"approximate"`
}

var cityCenters = map[string]struct{ lat, lon float64 }{
	"москва":          {55.7558, 37.6173},
	"санкт-петербург": {59.9386, 30.3141},
	"балашиха":        {55.7963, 37.9382},
	"химки":           {55.8888, 37.4303},
	"мытищи":          {55.9105, 37.7363},
	"подольск":        {55.4312, 37.5457},
	"королев":         {55.9163, 37.8545},
	"люберцы":         {55.6765, 37.8933},
	"красногорск":     {55.8311, 37.3302},
	"одинцово":        {55.678, 37.263},
	"казань":          {55.7961, 49.1064},
	"нижний новгород": {56.3269, 44.0059},
	"екатеринбург":    {56.8389, 60.6057},
	"новосибирск":     {55.0302, 82.9204},
}

func searchMapPoint(point domain.Coordinates, city string) *mapPointJSON {
	if point.Valid() {
		point = point.Approximate()
		return &mapPointJSON{Lat: *point.Lat, Lon: *point.Lon, Source: "listing", Approximate: true}
	}
	key := strings.ToLower(strings.Join(strings.Fields(city), " "))
	center, ok := cityCenters[strings.ReplaceAll(key, "ё", "е")]
	if !ok {
		return nil
	}
	return &mapPointJSON{Lat: center.lat, Lon: center.lon, Source: "city", Approximate: true}
}
