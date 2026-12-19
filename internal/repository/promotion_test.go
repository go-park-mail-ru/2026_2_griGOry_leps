package repository

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func TestPromotionPaymentHTTP(t *testing.T) {
	f := newSellerFixture(t)
	sessions := NewSessionRepository(f.pool)
	for token, user := range map[string]int32{"owner": f.seller, "buyer": f.buyer} {
		require.NoError(t, sessions.Create(t.Context(), token, user, time.Now().Add(time.Hour)))
	}
	auth := usecase.NewAuthUsecase(NewUserRepository(f.pool), sessions, nil, nil)
	server := newJourneyAds(t, f.pool, NewFavoritesRepository(f.pool), auth)
	j := journey{t: t, gateway: server.Config.Handler}
	path := func(status string) string {
		id := f.ad(t, f.bikes, "Bike", 100, status, 0)
		return fmt.Sprintf("/api/listings/%d/promotion/payments", id)
	}
	plans := j.get("/api/listings/promotion/plans", "owner")
	require.Equal(t, 200, plans.Code)
	require.JSONEq(t, `[{"days":3,"price_kopecks":9900},{"days":7,"price_kopecks":19900},{"days":14,"price_kopecks":34900}]`, plans.Body.String())
	for days, price := range map[int]int{3: 9900, 7: 19900, 14: 34900} {
		url := path("active")
		order := j.change(http.MethodPost, fmt.Sprintf("%s?days=%d", url, days), "owner").json(t)
		require.Equal(t, float64(price), order["price_kopecks"])
		require.Equal(t, float64(days*24), order["duration_hours"])
		paid := j.change(http.MethodPost, fmt.Sprintf("%s/%.0f/confirm", url, order["payment_id"]), "owner").json(t)
		from, err := time.Parse(time.RFC3339, paid["paid_at"].(string))
		require.NoError(t, err)
		until, err := time.Parse(time.RFC3339, paid["expires_at"].(string))
		require.NoError(t, err)
		require.Equal(t, time.Duration(days)*24*time.Hour, until.Sub(from))
	}
	start := path("active")
	for _, invalid := range []string{"0", "5", "abc", "3&days=7"} {
		require.Equal(t, 400, j.change(http.MethodPost, start+"?days="+invalid, "owner").Code)
	}
	require.Equal(t, 401, j.change(http.MethodPost, start, "").Code)
	require.Equal(t, 403, j.change(http.MethodPost, start, "buyer").Code)
	require.Equal(t, 409, j.change(http.MethodPost, path("draft"), "owner").Code)
	pending := j.change(http.MethodPost, start, "owner")
	require.Equal(t, 200, pending.Code, pending.Body.String())
	p := pending.json(t)
	require.Nil(t, p["paid_at"])
	require.Equal(t, float64(19900), p["price_kopecks"])
	require.Equal(t, float64(168), p["duration_hours"])
	require.Equal(t, p, j.change(http.MethodPost, start, "owner").json(t))
	suffix := fmt.Sprintf("/%.0f/confirm", p["payment_id"])
	require.Equal(t, 404, j.change(http.MethodPost, path("active")+suffix, "owner").Code)
	require.Equal(t, 403, j.change(http.MethodPost, start+suffix, "buyer").Code)
	paid := j.change(http.MethodPost, start+suffix, "owner")
	require.Equal(t, 200, paid.Code, paid.Body.String())
	require.NotNil(t, paid.json(t)["expires_at"])
	detail := fmt.Sprintf("/api/listings/%.0f", p["listing_id"])
	require.Equal(t, paid.json(t)["expires_at"], j.get(detail, "owner").json(t)["promoted_until"])
	require.NotContains(t, j.get(detail, "buyer").json(t), "promoted_until")
	for _, viewer := range []string{"owner", "buyer", ""} {
		items := j.get("/api/listings", viewer).json(t)["items"].([]any)
		found := false
		for _, raw := range items {
			card := raw.(map[string]any)
			if card["id"] == p["listing_id"] {
				found = true
				if viewer == "owner" {
					require.Equal(t, true, card["promoted"])
				}
			}
			if viewer != "owner" {
				require.NotContains(t, card, "promoted")
			}
		}
		require.True(t, found, "listing missing for viewer %q", viewer)
	}
	require.Equal(t, paid.json(t), j.change(http.MethodPost, start+suffix, "owner").json(t))
	require.Equal(t, 409, j.change(http.MethodPost, start, "owner").Code)
}

func TestPromotionFeed(t *testing.T) {
	t.Run("public", func(t *testing.T) { testPromotionFeed(t, false) })
	t.Run("personalized", func(t *testing.T) { testPromotionFeed(t, true) })
}
func testPromotionFeed(t *testing.T, personalized bool) {
	f := newSellerFixture(t)
	ctx := t.Context()
	old := f.ad(t, f.bikes, "Old", 300, "active", 3*time.Hour)
	middle := f.ad(t, f.bikes, "Middle", 200, "active", time.Hour)
	newest := f.ad(t, f.bikes, "Newest", 100, "active", 0)
	payments := usecase.NewPromotionUsecase(NewListingRepository(f.pool), NewTransactor(f.pool))
	feed := usecase.NewAdUsecase(NewAdRepository(f.pool))
	var viewer domain.Viewer
	if personalized {
		viewer.UserID = f.buyer
	}
	list := func(limit int, cursor, sort string) domain.AdPage {
		t.Helper()
		page, err := feed.List(ctx, domain.ListAdsParams{Viewer: viewer, Limit: limit, Cursor: cursor, Sort: sort})
		require.NoError(t, err)
		return page
	}
	stale, err := payments.Payment(ctx, f.seller, old, 0, 3)
	require.NoError(t, err)
	pending, err := payments.Payment(ctx, f.seller, old, 0, 7)
	require.NoError(t, err)
	require.NotEqual(t, stale.PaymentID, pending.PaymentID)
	require.Equal(t, 19900, pending.PriceKopecks)
	_, err = payments.Payment(ctx, f.seller, old, stale.PaymentID, 0)
	require.ErrorIs(t, err, domain.ErrPromotionPaymentNotFound)
	ordinary := []int32{newest, middle, old}
	require.Equal(t, ordinary, adIDs(list(5, "", "").Items))
	type result struct {
		p   domain.PromotionPayment
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			p, err := payments.Payment(ctx, f.seller, old, pending.PaymentID, 0)
			results <- result{p, err}
		}()
	}
	a, b := <-results, <-results
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.Equal(t, a.p, b.p)
	require.Equal(t, 168*time.Hour, a.p.ExpiresAt.Sub(*a.p.PaidAt))
	require.Equal(t, ordinary, adIDs(list(5, "", "price_asc").Items))
	first := list(1, "", "")
	// A newly promoted listing must still appear in the original scroll.
	other, err := payments.Payment(ctx, f.seller, middle, 0, 7)
	require.NoError(t, err)
	_, err = payments.Payment(ctx, f.seller, middle, other.PaymentID, 0)
	require.NoError(t, err)
	promoted := list(1, "", "")
	require.Equal(t, []int32{middle}, adIDs(promoted.Items))
	require.Equal(t, []int32{old, newest}, adIDs(list(5, promoted.NextCursor, "").Items))
	require.Equal(t, []int32{old}, adIDs(first.Items))
	require.Equal(t, 3, first.Total)
	// End the promotion after the first page, preserving its original start.
	_, err = f.pool.ExecContext(ctx, "UPDATE listing_promotion SET expires_at=clock_timestamp() WHERE paid_at IS NOT NULL")
	require.NoError(t, err)
	require.Equal(t, ordinary, adIDs(list(5, "", "").Items))
	second := list(1, first.NextCursor, "")
	require.Equal(t, []int32{newest}, adIDs(second.Items))
	require.Equal(t, []int32{middle}, adIDs(list(5, second.NextCursor, "").Items))
	retry, err := payments.Payment(ctx, f.seller, old, pending.PaymentID, 0)
	require.NoError(t, err)
	require.True(t, retry.ExpiresAt.Before(*a.p.ExpiresAt))
	next, err := payments.Payment(ctx, f.seller, old, 0, 7)
	require.NoError(t, err)
	require.NotEqual(t, pending.PaymentID, next.PaymentID)
	_, err = payments.Payment(ctx, f.seller, old, next.PaymentID, 0)
	require.NoError(t, err)
	_, err = f.pool.ExecContext(ctx, "UPDATE ad SET status='closed' WHERE id=$1", old)
	require.NoError(t, err)
	require.Equal(t, ordinary[:2], adIDs(list(5, "", "").Items))
	_, err = payments.Payment(ctx, f.seller, old, next.PaymentID, 0)
	require.ErrorIs(t, err, domain.ErrListingNotActive)
	_, err = f.pool.ExecContext(ctx, "UPDATE ad SET status='active' WHERE id=$1", old)
	require.NoError(t, err)
	require.Equal(t, ordinary, adIDs(list(5, "", "").Items))
}
