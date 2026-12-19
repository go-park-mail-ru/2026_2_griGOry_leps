package repository

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func TestFeedRecentInterests(t *testing.T) {
	f := newSellerFixture(t)
	ctx := t.Context()
	repo := NewAdRepository(f.pool)
	ads := usecase.NewAdUsecase(repo)
	buyer := domain.Viewer{UserID: f.buyer}

	category := func(slug string) int32 {
		var id int32
		require.NoError(t, f.pool.QueryRowContext(ctx,
			"SELECT category_id FROM category WHERE slug=$1",
			slug).Scan(&id))
		return id
	}

	appliances := category("home-appliances")
	kitchen := category("home-kitchen")

	kettle := f.ad(t, appliances, "Электрический чайник", 400,
		domain.AdStatusActive, 5*time.Hour)

	toaster := f.ad(t, appliances, "Тостер", 300,
		domain.AdStatusActive, 4*time.Hour)

	cup := f.ad(t, kitchen, "Чашка", 200,
		domain.AdStatusActive, 3*time.Hour)

	bike := f.ad(t, f.bikes, "Велосипед", 100,
		domain.AdStatusActive, 2*time.Hour)

	book := f.ad(t, f.books, "Книга", 500,
		domain.AdStatusActive, time.Hour)

	for _, status := range []string{
		domain.AdStatusDraft,
		domain.AdStatusClosed,
		domain.AdStatusSold,
	} {
		f.ad(t, appliances, "Чайник", 100, status, 0)
	}

	list := func(p domain.ListAdsParams) domain.AdPage {
		t.Helper()
		page, err := ads.List(ctx, p)
		require.NoError(t, err)
		return page
	}

	home := domain.ListAdsParams{Viewer: buyer}
	newest := []int32{book, bike, cup, toaster, kettle}

	require.Equal(t, newest, adIDs(list(home).Items))

	for range 2 {
		search := list(domain.ListAdsParams{
			Viewer: buyer,
			Query:  " ЧАЙНИК ",
			Limit:  1,
		})

		require.Equal(t, []int32{kettle}, adIDs(search.Items))

		list(domain.ListAdsParams{
			Viewer: buyer,
			Query:  "ЧАЙНИК",
			Cursor: search.NextCursor,
		})

		list(domain.ListAdsParams{
			Viewer: buyer,
			Query:  "ЧАЙНИК",
			Offset: 1,
		})
	}

	res, err := f.pool.ExecContext(ctx,
		"UPDATE feed_interest SET occurred_at=now()-interval '1 day'")
	require.NoError(t, err)

	count, err := res.RowsAffected()
	require.NoError(t, err)

	require.EqualValues(t, 2, count,
		"догрузка поиска не добавляет событий")

	page := list(home)

	require.Equal(t, 5, page.Total)
	require.Equal(t,
		[]int32{kettle, toaster, cup, book, bike},
		adIDs(page.Items))

	require.Equal(t, newest, adIDs(list(domain.ListAdsParams{
		Viewer: domain.Viewer{UserID: f.seller},
	}).Items))

	require.Equal(t, newest, adIDs(list(domain.ListAdsParams{
		Viewer: buyer,
		Sort:   domain.AdSortNewest,
	}).Items))

	require.Equal(t, []int32{bike}, adIDs(list(domain.ListAdsParams{
		Viewer:     buyer,
		CategoryID: f.bikes,
	}).Items))

	list(domain.ListAdsParams{
		Viewer: buyer,
		Query:  "Велосипед",
	})

	first := list(domain.ListAdsParams{
		Viewer: buyer,
		Limit:  2,
	})

	require.Equal(t, []int32{kettle, bike}, adIDs(first.Items),
		"два вчерашних поиска сильнее одного сегодняшнего")

	require.NotEmpty(t, first.NextCursor)

	views := NewListingRepository(f.pool)

	for range 3 {
		n, err := views.RecordView(ctx, book, buyer)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
	}

	require.NoError(t, f.pool.QueryRowContext(ctx,
		"SELECT count(*) FROM feed_interest WHERE viewer=$1 AND ad_id=$2",
		viewerKey(buyer), book).Scan(&count))

	require.EqualValues(t, 3, count)
	require.Equal(t, book, list(home).Items[0].ID)

	next := list(domain.ListAdsParams{
		Viewer: buyer,
		Cursor: first.NextCursor,
	})

	require.Equal(t, []int32{toaster, cup, book},
		adIDs(next.Items))

	_, err = f.pool.ExecContext(ctx, `
        UPDATE feed_interest
        SET occurred_at=now()-interval '15 days'
        WHERE query='чайник' OR ad_id IS NOT NULL
    `)
	require.NoError(t, err)

	require.Equal(t, bike, list(home).Items[0].ID)

	_, err = f.pool.ExecContext(ctx, `
        UPDATE feed_interest
        SET occurred_at=now()-interval '31 days'
    `)
	require.NoError(t, err)

	require.Equal(t, newest, adIDs(list(home).Items))

	require.NoError(t, repo.DeleteOldInterests(ctx))

	require.NoError(t, f.pool.QueryRowContext(ctx,
		"SELECT count(*) FROM feed_interest").Scan(&count))

	require.Zero(t, count)
}
