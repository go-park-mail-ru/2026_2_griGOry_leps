package domain

import "math"

type MapBounds struct {
	MinLat, MaxLat float64
	MinLon, MaxLon float64
}

func (b MapBounds) Valid() bool {
	return b.MinLat >= -90 && b.MinLat < b.MaxLat && b.MaxLat <= 90 &&
		b.MinLon >= -180 && b.MinLon < b.MaxLon && b.MaxLon <= 180
}

func (p Coordinates) Approximate() Coordinates {
	if !p.Valid() {
		return Coordinates{}
	}
	lat := math.RoundToEven(*p.Lat*100) / 100
	lon := math.RoundToEven(*p.Lon*100) / 100
	return Coordinates{Lat: &lat, Lon: &lon}
}
