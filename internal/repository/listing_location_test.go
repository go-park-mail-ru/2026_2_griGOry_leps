package repository

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func TestListingLocationSearch(t *testing.T) {
	f := newSellerFixture(t)
	ctx := t.Context()
	listings := NewListingRepository(f.pool)
	ads := NewAdRepository(f.pool)
	lat, lon, price := 55.8, 37.5, int64(120000)
	point := domain.Coordinates{Lat: &lat, Lon: &lon}
	id, err := listings.Create(ctx, domain.ListingState{
		UserID: f.seller, CategoryID: &f.bikes, Title: "Bike", Price: &price,
		City: "Москва", Status: domain.AdStatusActive, Location: point,
	})
	require.NoError(t, err)
	f.ad(t, f.bikes, "Bike", price, domain.AdStatusDraft, 0)
	f.ad(t, f.books, "Bike", price, domain.AdStatusActive, 0)
	f.ad(t, f.bikes, "Bike", price+1, domain.AdStatusActive, 0)

	check := func(want domain.Coordinates) {
		t.Helper()
		listing, err := listings.Get(ctx, id, f.buyer)
		require.NoError(t, err)
		require.Equal(t, want, listing.Location)
		items, total, err := ads.List(ctx, domain.AdFilter{Query: "bike", City: "Москва", CategoryIDs: []int32{f.bikes}, PriceMax: &price, Limit: 10})
		require.NoError(t, err)
		require.Equal(t, 1, total)
		require.Equal(t, []int32{id}, adIDs(items))
		require.Equal(t, want, items[0].Location)
	}
	check(point)
	state, err := listings.GetStateForUpdate(ctx, id)
	require.NoError(t, err)
	require.Equal(t, point, state.Location)
	state.Location = domain.Coordinates{}
	require.NoError(t, listings.Update(ctx, id, state))
	check(domain.Coordinates{})
	_, err = f.pool.ExecContext(ctx, "UPDATE ad SET latitude=10 WHERE id=$1", id)
	require.Error(t, err)
}
