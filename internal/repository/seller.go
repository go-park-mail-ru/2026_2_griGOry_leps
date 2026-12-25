package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/jackc/pgx/v5/pgtype"
)

type SellerRepository struct {
	pool *sql.DB
}

func NewSellerRepository(pool *sql.DB) *SellerRepository {
	return &SellerRepository{pool: pool}
}

func (r *SellerRepository) Get(ctx context.Context, id int32) (domain.SellerProfile, error) {
	var s domain.SellerProfile
	s.ID = id
	err := r.pool.QueryRowContext(ctx, getSellerQuery, id).Scan(
		&s.Rating, &s.ReviewsCount, &s.CompletedSalesCount, &s.ActiveListingsCount,
	)
	if err != nil {
		return domain.SellerProfile{}, fmt.Errorf("get seller: %w", err)
	}
	return s, nil
}

func (r *SellerRepository) Stats(ctx context.Context, id int32) (domain.SellerStats, error) {
	var s domain.SellerStats
	if err := r.pool.QueryRowContext(ctx, sellerStatsQuery, id).Scan(&s.Rating, &s.ReviewsCount); err != nil {
		return domain.SellerStats{}, fmt.Errorf("get seller stats: %w", err)
	}
	return s, nil
}

func (r *SellerRepository) ListAds(ctx context.Context, f domain.SellerAdFilter) (domain.SellerAdPage, error) {
	if f.Offset < 0 || f.Limit < 0 {
		return domain.SellerAdPage{}, fmt.Errorf("negative pagination")
	}

	page := domain.SellerAdPage{AdPage: domain.AdPage{Limit: f.Limit, Offset: f.Offset}}
	err := readOnly(ctx, r.pool, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, countSellerAdsQuery, f.SellerID, f.CategoryID).Scan(&page.Total); err != nil {
			return fmt.Errorf("count seller ads: %w", err)
		}

		rows, err := tx.QueryContext(ctx, listSellerAdsQuery, f.SellerID, f.CategoryID, f.Sort, f.Limit, f.Offset)
		if err != nil {
			return fmt.Errorf("list seller ads: %w", err)
		}
		if page.Items, err = scanAds(rows); err != nil {
			return err
		}

		rows, err = tx.QueryContext(ctx, listSellerCategoriesQuery, f.SellerID)
		if err != nil {
			return fmt.Errorf("list seller categories: %w", err)
		}
		defer func() { _ = rows.Close() }()
		page.Categories = make([]domain.SellerCategory, 0)
		for rows.Next() {
			var c domain.SellerCategory
			if err := rows.Scan(&c.ID, &c.Name, &c.Count); err != nil {
				return fmt.Errorf("scan seller category: %w", err)
			}
			page.Categories = append(page.Categories, c)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read seller categories: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.SellerAdPage{}, err
	}
	return page, nil
}

func (r *SellerRepository) ListReviews(ctx context.Context, f domain.ReviewFilter) (domain.ReviewPage, error) {
	if f.Offset < 0 || f.Limit < 0 {
		return domain.ReviewPage{}, fmt.Errorf("negative pagination")
	}

	page := domain.ReviewPage{Limit: f.Limit, Offset: f.Offset}
	err := readOnly(ctx, r.pool, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, countSellerReviewsQuery, f.SellerID, f.WithPhotos).Scan(&page.Total); err != nil {
			return fmt.Errorf("count seller reviews: %w", err)
		}

		var err error
		if page.Items, err = listReviews(ctx, tx, f); err != nil {
			return err
		}
		page.ReviewSummary, err = reviewSummary(ctx, tx, f.SellerID)
		return err
	})
	if err != nil {
		return domain.ReviewPage{}, err
	}
	return page, nil
}

func listReviews(ctx context.Context, tx *sql.Tx, f domain.ReviewFilter) ([]domain.Review, error) {
	rows, err := tx.QueryContext(ctx, listSellerReviewsQuery, f.SellerID, f.WithPhotos, f.Sort, f.Limit, f.Offset)
	if err != nil {
		return nil, fmt.Errorf("list seller reviews: %w", err)
	}
	defer func() { _ = rows.Close() }()

	reviews := make([]domain.Review, 0)
	for rows.Next() {
		var rv domain.Review
		err := rows.Scan(&rv.ID, &rv.Author.ID,
			&rv.Rating, &rv.Text, &rv.ListingTitle, &rv.CreatedAt, pgtype.NewMap().SQLScanner(&rv.Photos))
		if err != nil {
			return nil, fmt.Errorf("scan review: %w", err)
		}
		reviews = append(reviews, rv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reviews: %w", err)
	}
	return reviews, nil
}

func reviewSummary(ctx context.Context, tx *sql.Tx, sellerID int32) (domain.ReviewSummary, error) {
	summary := domain.ReviewSummary{Distribution: map[int]int{1: 0, 2: 0, 3: 0, 4: 0, 5: 0}}
	if err := tx.QueryRowContext(ctx, sellerRatingQuery, sellerID).Scan(&summary.Rating); err != nil {
		return domain.ReviewSummary{}, fmt.Errorf("get seller rating: %w", err)
	}

	rows, err := tx.QueryContext(ctx, sellerRatingDistributionQuery, sellerID)
	if err != nil {
		return domain.ReviewSummary{}, fmt.Errorf("get rating distribution: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var stars, count int
		if err := rows.Scan(&stars, &count); err != nil {
			return domain.ReviewSummary{}, fmt.Errorf("scan rating distribution: %w", err)
		}
		summary.Distribution[stars] = count
	}
	if err := rows.Err(); err != nil {
		return domain.ReviewSummary{}, fmt.Errorf("read rating distribution: %w", err)
	}
	return summary, nil
}

func (r *SellerRepository) ReviewedOrderListings(ctx context.Context, buyerID, orderID int32) ([]int32, error) {
	rows, err := r.pool.QueryContext(ctx, reviewedOrderListingsQuery, orderID, buyerID)
	if err != nil {
		return nil, fmt.Errorf("get reviewed order listings: %w", err)
	}
	listings, err := collectRows(rows, func(row scanner) (sql.NullInt32, error) {
		var id sql.NullInt32
		err := row.Scan(&id)
		return id, err
	})
	if err != nil {
		return nil, fmt.Errorf("read reviewed order listings: %w", err)
	}
	if len(listings) == 0 {
		return nil, domain.ErrOrderNotFound
	}

	ids := make([]int32, 0, len(listings))
	for _, listing := range listings {
		if listing.Valid {
			ids = append(ids, listing.Int32)
		}
	}
	return ids, nil
}

func (r *SellerRepository) CreateOrderReview(ctx context.Context, review domain.OrderReview) error {
	var eligible, saved bool
	err := r.pool.QueryRowContext(ctx, createOrderReviewQuery,
		review.OrderID, review.BuyerID, review.ListingID, review.Rating, review.Text,
	).Scan(&eligible, &saved)
	switch {
	case err != nil:
		return fmt.Errorf("create order review: %w", err)
	case !eligible:
		return domain.ErrOrderNotFound
	case !saved:
		return domain.ErrReviewAlreadyExists
	}
	return nil
}

func (r *SellerRepository) CreateReport(ctx context.Context, report domain.SellerReport) error {
	_, err := r.pool.ExecContext(ctx, createSellerReportQuery, report.SellerID, report.ReporterID, report.Reason, report.Comment)
	if err != nil {
		return fmt.Errorf("create seller report: %w", err)
	}
	return nil
}
