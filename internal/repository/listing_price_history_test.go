package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func TestListingPublicPriceHistory(t *testing.T) {
	f := newSellerFixture(t)
	ctx := t.Context()
	repo := NewListingRepository(f.pool)
	id := f.ad(t, f.bikes, "Bike", 100, domain.AdStatusDraft, 0)
	save := func(status string, price int64) {
		t.Helper()
		_, err := f.pool.ExecContext(ctx, "UPDATE ad SET status = $2, price = $3 WHERE id = $1", id, status, price)
		require.NoError(t, err)
	}
	history := func(viewer int32) []domain.ListingPricePoint {
		t.Helper()
		listing, err := repo.Get(ctx, id, viewer)
		require.NoError(t, err)
		return listing.PriceHistory
	}

	save("draft", 200)
	save("moderation", 300)
	save("active", 300)
	var published time.Time
	require.NoError(t, f.pool.QueryRowContext(ctx,
		"SELECT changed_at FROM ad_status_event WHERE ad_id = $1 AND status = 'active'", id).Scan(&published))
	first := history(0)
	require.Len(t, first, 1)
	require.Equal(t, int64(300), first[0].Price)
	require.True(t, published.Equal(first[0].ChangedAt))
	require.Len(t, history(f.seller), 3)

	save("moderation", 400)
	save("rejected", 400)
	save("moderation", 300)
	save("active", 300)
	require.Equal(t, first, history(f.buyer))

	save("moderation", 500)
	save("active", 500)
	save("sold", 500)
	points := history(f.buyer)
	require.Len(t, points, 2)
	require.Equal(t, first[0], points[0])
	require.Equal(t, int64(500), points[1].Price)
}
