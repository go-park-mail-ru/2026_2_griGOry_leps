package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type sellerFixture struct {
	pool   *sql.DB
	seller int32
	buyer  int32
	bikes  int32
	books  int32
}

func newSellerFixture(t *testing.T) sellerFixture {
	t.Helper()
	pool := newTestPool(t)
	ctx := context.Background()
	users := NewUserRepository(pool)

	seller, err := users.Create(ctx, "seller@goget.pw", "hash", "Тимур", "+79990000001")
	require.NoError(t, err)
	buyer, err := users.Create(ctx, "buyer@goget.pw", "hash", "Анна", "+79990000002")
	require.NoError(t, err)

	var bikes, books int32
	err = pool.QueryRowContext(ctx, "SELECT category_id FROM category WHERE slug = 'sport-bikes'").Scan(&bikes)
	require.NoError(t, err)
	err = pool.QueryRowContext(ctx, "SELECT category_id FROM category WHERE slug = 'books'").Scan(&books)
	require.NoError(t, err)

	return sellerFixture{pool: pool, seller: seller.ID, buyer: buyer.ID, bikes: bikes, books: books}
}

func (f sellerFixture) ad(t *testing.T, categoryID int32, title string, price int64, status string, age time.Duration) int32 {
	t.Helper()
	var id int32
	err := f.pool.QueryRowContext(context.Background(), `INSERT INTO ad
		(user_id, category_id, title, price, city, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'Москва', $5, now() - $6::float8 * interval '1 second', now() - $6::float8 * interval '1 second')
		RETURNING id`, f.seller, categoryID, title, price, status, age.Seconds()).Scan(&id)
	require.NoError(t, err)
	return id
}

func adIDs(ads []domain.Ad) []int32 {
	ids := make([]int32, 0, len(ads))
	for _, ad := range ads {
		ids = append(ids, ad.ID)
	}
	return ids
}

func expectMyAds(mock sqlmock.Sqlmock, f domain.MyAdFilter, counts map[string]int, ads ...domain.Ad) {
	rows := sqlmock.NewRows([]string{"status", "count"})
	for status, count := range counts {
		rows.AddRow(status, count)
	}
	mock.ExpectBegin()
	mock.ExpectQuery(countMyAdsQuery).WithArgs(f.UserID).WillReturnRows(rows).RowsWillBeClosed()
	mock.ExpectQuery(listMyAdsQuery).WithArgs(f.UserID, f.Status, f.Limit, f.Offset).WillReturnRows(cardMockRows(true, ads...)).RowsWillBeClosed()
	mock.ExpectCommit()
}

func TestListingViewsByDay(t *testing.T) {
	f := newSellerFixture(t)
	ctx := context.Background()
	id := f.ad(t, 2, "Bike", 100, domain.AdStatusActive, 0)
	_, err := f.pool.ExecContext(ctx, `INSERT INTO favorites(user_id, ad_id) VALUES ($1, $2)`, f.buyer, id)
	require.NoError(t, err)
	_, err = f.pool.ExecContext(ctx, `WITH c AS (INSERT INTO cart(user_id) VALUES ($1) ON CONFLICT (user_id) DO UPDATE SET user_id = EXCLUDED.user_id RETURNING id)
		INSERT INTO cart_item(cart_id, ad_id, seller_id) SELECT id, $2, $3 FROM c`, f.buyer, id, f.seller)
	require.NoError(t, err)
	_, err = f.pool.ExecContext(ctx, `WITH c AS (INSERT INTO conversation(ad_id, buyer_id, seller_id) VALUES ($1, $2, $3) RETURNING room_id)
		INSERT INTO message(room_id, sender_id, text) SELECT room_id, $2, msg FROM c CROSS JOIN (VALUES ('one'), ('two')) AS messages(msg)`, id, f.buyer, f.seller)
	require.NoError(t, err)
	today := time.Now().In(time.FixedZone("MSK", 3*60*60))
	expected := make([]domain.DailyViews, 0)
	for _, age := range []int{30, 29, 6, 5, 4, 3, 2, 0} {
		date := today.AddDate(0, 0, -age).Format("2006-01-02")
		_, err := f.pool.ExecContext(ctx, `INSERT INTO views(ad_id, is_first, view_at) VALUES ($1, true, $2)`, id, date+" 00:00:00+03")
		require.NoError(t, err)
		if age < 30 {
			expected = append(expected, domain.DailyViews{Date: date, Count: 1})
		}
	}
	repo := NewListingRepository(f.pool)
	owner, err := repo.Get(ctx, id, f.seller)
	require.NoError(t, err)
	require.EqualValues(t, 8, owner.ViewsCount)
	require.Equal(t, expected, owner.ViewsByDay)
	require.Equal(t, domain.ListingActivity{Favorites: 1, Contacts: 1, Carts: 1}, owner.Activity)
	visitor, err := repo.Get(ctx, id, 0)
	require.NoError(t, err)
	require.Empty(t, visitor.ViewsByDay)
	require.Zero(t, visitor.Activity)
	items, _, err := NewAdRepository(f.pool).ListByUser(ctx, domain.MyAdFilter{UserID: f.seller, Limit: 1})
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, owner.ViewsCount, items[0].ViewsCount)
	for i := 0; i < 2; i++ {
		count, err := repo.RecordView(ctx, id, domain.Viewer{UserID: f.buyer})
		require.NoError(t, err)
		require.EqualValues(t, 9, count)
	}
}

func TestAdRepo_ListByUser(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := NewAdRepository(db)
	counts := map[string]int{"active": 2, "draft": 1, "rejected": 1}
	f := domain.MyAdFilter{UserID: 1, Limit: 3}
	expectMyAds(mock, f, counts, domain.Ad{ID: 2}, domain.Ad{ID: 3}, domain.Ad{ID: 1})
	items, actual, err := repo.ListByUser(context.Background(), f)
	require.NoError(t, err)
	require.Equal(t, counts, actual)
	require.Equal(t, []int32{2, 3, 1}, adIDs(items))
	f = domain.MyAdFilter{UserID: 1, Status: domain.AdStatusActive, Limit: 10, Offset: 1}
	expectMyAds(mock, f, counts, domain.Ad{ID: 1, Status: domain.AdStatusActive})
	items, _, err = repo.ListByUser(context.Background(), f)
	require.NoError(t, err)
	require.Equal(t, []int32{1}, adIDs(items))
	f = domain.MyAdFilter{UserID: 2, Limit: 10}
	expectMyAds(mock, f, nil)
	items, actual, err = repo.ListByUser(context.Background(), f)
	require.NoError(t, err)
	require.Empty(t, items)
	require.Empty(t, actual)
}

func TestAdRepo_ListByUser_DraftWithoutPriceAndClosed(t *testing.T) {
	db, mock := newSQLMock(t)
	f := domain.MyAdFilter{UserID: 1, Limit: 10}
	counts := map[string]int{"draft": 1, "closed": 1}
	expectMyAds(mock, f, counts, domain.Ad{ID: 2, Status: "closed", CloseReason: "changed_mind", UpdatedAt: time.Now()}, domain.Ad{ID: 1, Status: "draft"})
	items, actual, err := NewAdRepository(db).ListByUser(context.Background(), f)
	require.NoError(t, err)
	require.Equal(t, counts, actual)
	require.Equal(t, []int32{2, 1}, adIDs(items))
	require.Equal(t, "changed_mind", items[0].CloseReason)
	require.WithinDuration(t, time.Now(), items[0].UpdatedAt, time.Minute)
	require.Nil(t, items[1].Price)
	require.Zero(t, items[1].CategoryID)
}

func TestAdRepo_IsFreeInFeed(t *testing.T) {
	db, mock := newSQLMock(t)
	f := domain.AdFilter{Limit: 10}
	expectAdList(mock, f, 1, domain.Ad{ID: 1, Price: price(0), IsFree: true, Status: domain.AdStatusActive})
	items, _, err := NewAdRepository(db).List(context.Background(), f)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.True(t, items[0].IsFree)
	require.Equal(t, int64(0), *items[0].Price)
}

func TestListingRepo_CategoryDelivery(t *testing.T) {
	f := newSellerFixture(t)
	ctx := context.Background()
	repo := NewListingRepository(f.pool)
	_, err := f.pool.ExecContext(ctx, "UPDATE category SET delivery_allowed = false WHERE slug = 'books'")
	require.NoError(t, err)

	allowed, err := repo.CategoryAllowsDelivery(ctx, f.bikes)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = repo.CategoryAllowsDelivery(ctx, f.books)
	require.NoError(t, err)
	require.False(t, allowed)
	_, err = repo.CategoryAllowsDelivery(ctx, 9999)
	require.ErrorIs(t, err, domain.ErrInvalidCategory)

	categories, err := repo.ListCategories(ctx)
	require.NoError(t, err)
	bySlug := make(map[string]domain.Category, len(categories))
	for _, c := range categories {
		bySlug[c.Slug] = c
	}
	require.True(t, bySlug["sport-bikes"].DeliveryAllowed)
	require.NotNil(t, bySlug["sport-bikes"].ParentID)
	require.Equal(t, bySlug["sport"].ID, *bySlug["sport-bikes"].ParentID)
	require.False(t, bySlug["books"].DeliveryAllowed)
}

func TestListingRepo_ActiveOrderOnlyWhileUnpaid(t *testing.T) {
	f := newSellerFixture(t)
	ctx := context.Background()
	repo := NewListingRepository(f.pool)
	adID := f.ad(t, f.bikes, "Велосипед", 1000000, domain.AdStatusActive, time.Hour)

	order := func(status, payment string, payUntil time.Duration) int32 {
		t.Helper()
		var id int32
		err := f.pool.QueryRowContext(ctx, `INSERT INTO orders (buyer_id, idempotency_key, status, payment_method,
			payment_status, pay_until, recipient_name, recipient_phone, items_total, delivery_total)
			VALUES ($1, gen_random_uuid(), $2, 'card', $3, now() + $4::float8 * interval '1 second', 'Анна', '+79990000002', 1000000, 0)
			RETURNING id`, f.buyer, status, payment, payUntil.Seconds()).Scan(&id)
		require.NoError(t, err)
		_, err = f.pool.ExecContext(ctx, `INSERT INTO order_item (order_id, ad_id, seller_id, title, price)
			VALUES ($1, $2, $3, 'Велосипед', 1000000)`, id, adID, f.seller)
		require.NoError(t, err)
		return id
	}
	active := func() (int32, bool) {
		t.Helper()
		id, ok, err := repo.ActiveOrder(ctx, adID)
		require.NoError(t, err)
		return id, ok
	}

	order(domain.OrderPlaced, domain.PaymentPaid, -time.Hour)
	order(domain.OrderAwaitingPayment, domain.PaymentPending, -time.Minute)
	_, ok := active()
	require.False(t, ok)

	processing := order(domain.OrderAwaitingPayment, domain.PaymentProcessing, -time.Minute)
	id, ok := active()
	require.True(t, ok)
	require.Equal(t, processing, id)

	pending := order(domain.OrderAwaitingPayment, domain.PaymentPending, time.Hour)
	id, ok = active()
	require.True(t, ok)
	require.Equal(t, pending, id)
}

func TestAdRepo_NewestByPublication(t *testing.T) {
	f := newSellerFixture(t)
	ctx := context.Background()
	old := f.ad(t, f.bikes, "Черновик недели", 100000, domain.AdStatusActive, 7*24*time.Hour)
	fresh := f.ad(t, f.bikes, "Вчерашний", 100000, domain.AdStatusActive, 24*time.Hour)
	_, err := f.pool.ExecContext(ctx, `UPDATE ad SET published_at = now() - interval '1 minute' WHERE id = $1`, old)
	require.NoError(t, err)

	items, _, err := NewAdRepository(f.pool).List(ctx, domain.AdFilter{Sort: domain.AdSortNewest, Limit: 10})
	require.NoError(t, err)
	require.Equal(t, []int32{old, fresh}, adIDs(items))
	require.WithinDuration(t, time.Now().Add(-time.Minute), items[0].CreatedAt, 10*time.Second)
}
