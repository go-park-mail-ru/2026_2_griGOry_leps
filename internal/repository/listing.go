package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type ListingRepository struct {
	db DB
}

func NewListingRepository(db DB) *ListingRepository {
	return &ListingRepository{db: db}
}

func (r *ListingRepository) Get(ctx context.Context, id, viewerID int32) (domain.Listing, error) {
	db := conn(ctx, r.db)

	var (
		l                domain.Listing
		categoryID       *int32
		catName          string
		catPath          string
		photosJSON       []byte
		daysJSON         []byte
		priceHistoryJSON []byte
	)
	err := db.QueryRowContext(ctx, getListingQuery, id, viewerID).Scan(
		&l.ViewsCount, &daysJSON, &l.Activity.Favorites, &l.Activity.Contacts, &l.Activity.Carts,
		&l.PromotedUntil, &l.ID, &l.Seller.ID, &categoryID, &catName, &catPath,
		&l.Title, &l.Description, &l.Price, &l.IsFree, &l.IsNegotiable, &l.Condition,
		&l.City, &l.Address, &l.Location.Lat, &l.Location.Lon, &l.HasDelivery, &l.Status, &l.CloseReason, &l.RejectionReason,
		&l.PublishedAt, &l.CreatedAt, &l.UpdatedAt,
		&l.Seller.Rating, &l.Seller.ReviewsCount,
		&l.InCart, &photosJSON, &priceHistoryJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Listing{}, domain.ErrListingNotFound
	}
	if err != nil {
		return domain.Listing{}, fmt.Errorf("get listing: %w", err)
	}

	if categoryID != nil {
		l.Category = &domain.ListingCategory{ID: *categoryID, Name: catName, Path: catPath}
	}

	if err := json.Unmarshal(daysJSON, &l.ViewsByDay); err != nil {
		return domain.Listing{}, fmt.Errorf("decode listing views: %w", err)
	}
	if err := json.Unmarshal(photosJSON, &l.Photos); err != nil {
		return domain.Listing{}, fmt.Errorf("decode listing photos: %w", err)
	}
	if err := json.Unmarshal(priceHistoryJSON, &l.PriceHistory); err != nil {
		return domain.Listing{}, fmt.Errorf("decode listing price history: %w", err)
	}
	return l, nil
}

// RecordView засчитывает первый просмотр: вошедшего — по user_id, гостя — по ID браузера.
func (r *ListingRepository) RecordView(ctx context.Context, id int32, viewer domain.Viewer) (int64, error) {
	db := conn(ctx, r.db)
	var err error
	if viewer.UserID != 0 {
		_, err = db.ExecContext(ctx, recordUserViewQuery, id, viewer.UserID)
	} else {
		_, err = db.ExecContext(ctx, recordGuestViewQuery, id, viewer.VisitorID)
	}
	if err != nil {
		return 0, err
	}

	var total int64
	err = db.QueryRowContext(ctx, countListingViewsQuery, id).Scan(&total)

	if err == nil {
		recordInterest(ctx, db, recordOpenQuery, viewerKey(viewer), id)
	}

	return total, err
}

func (r *ListingRepository) GetStateForUpdate(ctx context.Context, id int32) (domain.ListingState, error) {
	db := conn(ctx, r.db)

	var s domain.ListingState
	err := db.QueryRowContext(ctx, getListingStateForUpdateQuery, id).Scan(
		&s.UserID, &s.Status, &s.CategoryID, &s.Title, &s.Description, &s.Price,
		&s.IsFree, &s.IsNegotiable, &s.Condition, &s.Address, &s.HasDelivery, &s.Location.Lat, &s.Location.Lon,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ListingState{}, domain.ErrListingNotFound
	}
	if err != nil {
		return domain.ListingState{}, fmt.Errorf("lock listing: %w", err)
	}

	rows, err := db.QueryContext(ctx, listingPhotosQuery, id)
	if err != nil {
		return domain.ListingState{}, fmt.Errorf("get listing photos: %w", err)
	}
	s.PhotoIDs, err = collectRows(rows, func(row scanner) (int32, error) {
		var id int32
		var url string
		err := row.Scan(&id, &url)
		return id, err
	})
	if err != nil {
		return domain.ListingState{}, fmt.Errorf("scan listing photos: %w", err)
	}
	return s, nil
}

func (r *ListingRepository) Create(ctx context.Context, s domain.ListingState) (int32, error) {
	var id int32
	err := conn(ctx, r.db).QueryRowContext(ctx, createListingQuery,
		s.UserID, s.Status, s.CategoryID, s.Title, s.Description, s.Price,
		s.IsFree, s.IsNegotiable, s.Condition, s.Address, s.HasDelivery, s.City, s.Location.Lat, s.Location.Lon,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("create listing: %w", err)
	}
	return id, nil
}

func (r *ListingRepository) Update(ctx context.Context, id int32, s domain.ListingState) error {
	_, err := conn(ctx, r.db).ExecContext(ctx, updateListingQuery, id,
		s.Status, s.CategoryID, s.Title, s.Description, s.Price,
		s.IsFree, s.IsNegotiable, s.Condition, s.Address, s.HasDelivery, s.Location.Lat, s.Location.Lon,
	)
	if err != nil {
		return fmt.Errorf("update listing: %w", err)
	}
	return nil
}

func (r *ListingRepository) SetPhotos(ctx context.Context, userID, listingID int32, photoIDs []int32) ([]string, error) {
	db := conn(ctx, r.db)
	if photoIDs == nil {
		photoIDs = []int32{}
	}

	rows, err := db.QueryContext(ctx, lockOwnPhotosQuery, photoIDs, userID, listingID)
	if err != nil {
		return nil, fmt.Errorf("lock photos: %w", err)
	}
	found, err := collectRows(rows, scanValue[int32])
	if err != nil {
		return nil, fmt.Errorf("scan photos: %w", err)
	}
	if len(found) != len(photoIDs) {
		return nil, domain.ErrInvalidPhotoID
	}

	rows, err = db.QueryContext(ctx, detachMissingPhotosQuery, listingID, photoIDs)
	if err != nil {
		return nil, fmt.Errorf("detach photos: %w", err)
	}
	removed, err := collectRows(rows, scanValue[string])
	if err != nil {
		return nil, fmt.Errorf("scan detached photos: %w", err)
	}

	if _, err := db.ExecContext(ctx, shiftPhotoPositionsQuery, listingID); err != nil {
		return nil, fmt.Errorf("shift photos: %w", err)
	}
	if _, err := db.ExecContext(ctx, attachPhotosQuery, listingID, photoIDs); err != nil {
		return nil, fmt.Errorf("attach photos: %w", err)
	}
	return removed, nil
}

func (r *ListingRepository) Delete(ctx context.Context, id int32) ([]string, error) {
	db := conn(ctx, r.db)

	rows, err := db.QueryContext(ctx, deleteListingPhotosQuery, id)
	if err != nil {
		return nil, fmt.Errorf("get listing photos: %w", err)
	}
	urls, err := collectRows(rows, scanValue[string])
	if err != nil {
		return nil, fmt.Errorf("scan listing photos: %w", err)
	}

	if _, err := db.ExecContext(ctx, deleteListingQuery, id); err != nil {
		return nil, fmt.Errorf("delete listing: %w", err)
	}
	return urls, nil
}

func (r *ListingRepository) Close(ctx context.Context, id int32, reason string) error {
	if _, err := conn(ctx, r.db).ExecContext(ctx, closeListingQuery, id, reason); err != nil {
		return fmt.Errorf("close listing: %w", err)
	}
	return nil
}

func (r *ListingRepository) IsLeafCategory(ctx context.Context, id int32) (bool, error) {
	var ok bool
	if err := conn(ctx, r.db).QueryRowContext(ctx, isLeafCategoryQuery, id).Scan(&ok); err != nil {
		return false, fmt.Errorf("check category: %w", err)
	}
	return ok, nil
}

func (r *ListingRepository) CategoryAllowsDelivery(ctx context.Context, id int32) (bool, error) {
	var allowed bool
	err := conn(ctx, r.db).QueryRowContext(ctx, categoryAllowsDeliveryQuery, id).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, domain.ErrInvalidCategory
	}
	if err != nil {
		return false, fmt.Errorf("check category delivery: %w", err)
	}
	return allowed, nil
}

func (r *ListingRepository) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := conn(ctx, r.db).QueryContext(ctx, listCategoriesQuery)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	categories, err := collectRows(rows, func(row scanner) (domain.Category, error) {
		var c domain.Category
		err := row.Scan(&c.ID, &c.ParentID, &c.Name, &c.Slug, &c.DeliveryAllowed)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan categories: %w", err)
	}
	return categories, nil
}

func (r *ListingRepository) CreatePhoto(ctx context.Context, userID int32, url string) (int32, error) {
	var id int32
	if err := conn(ctx, r.db).QueryRowContext(ctx, createPhotoQuery, userID, url).Scan(&id); err != nil {
		return 0, fmt.Errorf("create photo: %w", err)
	}
	return id, nil
}

func (r *ListingRepository) DeleteStalePhotos(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := conn(ctx, r.db).QueryContext(ctx, deleteStalePhotosQuery, before)
	if err != nil {
		return nil, fmt.Errorf("delete stale photos: %w", err)
	}
	urls, err := collectRows(rows, scanValue[string])
	if err != nil {
		return nil, fmt.Errorf("scan stale photos: %w", err)
	}
	return urls, nil
}

func (r *ListingRepository) ActiveOrder(ctx context.Context, listingID int32) (int32, bool, error) {
	var id int32
	err := conn(ctx, r.db).QueryRowContext(ctx, activeOrderForListingQuery, listingID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("active order for listing: %w", err)
	}
	return id, true, nil
}
