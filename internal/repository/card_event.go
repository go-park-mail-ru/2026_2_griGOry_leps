package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type CardEventRepository struct {
	db DB
}

func NewCardEventRepository(db DB) *CardEventRepository {
	return &CardEventRepository{db: db}
}

func (r *CardEventRepository) Insert(ctx context.Context, batch domain.CardEventBatch) error {
	types := make([]string, len(batch.Events))
	sources := make([]string, len(batch.Events))
	listingIDs := make([]int32, len(batch.Events))
	times := make([]time.Time, len(batch.Events))
	for i, event := range batch.Events {
		types[i], sources[i], listingIDs[i], times[i] = event.Type, event.Source, event.ListingID, event.At
	}

	_, err := conn(ctx, r.db).ExecContext(ctx, insertCardEventsQuery,
		batch.SessionID, batch.Pointer, types, sources, listingIDs, times,
		batch.UTM.Source, batch.UTM.Medium, batch.UTM.Campaign)
	if err != nil {
		return fmt.Errorf("insert card events: %w", err)
	}
	return nil
}

func (r *CardEventRepository) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	res, err := conn(ctx, r.db).ExecContext(ctx, deleteOldCardEventsQuery, before)
	if err != nil {
		return 0, fmt.Errorf("delete old card events: %w", err)
	}
	return res.RowsAffected()
}
