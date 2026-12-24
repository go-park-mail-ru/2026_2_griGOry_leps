package delivery

import (
	"strings"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type mapPointJSON struct {
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Source string  `json:"source"`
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
		return &mapPointJSON{Lat: *point.Lat, Lon: *point.Lon, Source: "listing"}
	}
	key := strings.ToLower(strings.Join(strings.Fields(city), " "))
	center, ok := cityCenters[strings.ReplaceAll(key, "ё", "е")]
	if !ok {
		return nil
	}
	return &mapPointJSON{Lat: center.lat, Lon: center.lon, Source: "city"}
}
