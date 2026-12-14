package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func cardEventBatch() domain.CardEventBatch {
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	return domain.CardEventBatch{
		SessionID: "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
		Pointer:   "mouse",
		Events: []domain.CardEvent{
			{Type: "impression", Source: "home", ListingID: 42, At: at},
			{Type: "click", Source: "search", ListingID: 7, At: at.Add(time.Second)},
		},
	}
}

func TestCardEventRepository_Insert_SendsArrays(t *testing.T) {
	db, mock := newSQLMock(t)
	batch := cardEventBatch()
	mock.ExpectExec(insertCardEventsQuery).WithArgs(
		batch.SessionID, "mouse",
		[]string{"impression", "click"},
		[]string{"home", "search"},
		[]int32{42, 7},
		[]time.Time{batch.Events[0].At, batch.Events[1].At},
	).WillReturnResult(sqlmock.NewResult(0, 2))

	require.NoError(t, NewCardEventRepository(db).Insert(context.Background(), batch))
}

func TestCardEventRepository_Insert_WrapsError(t *testing.T) {
	db, mock := newSQLMock(t)
	dbErr := errors.New("db down")
	mock.ExpectExec(insertCardEventsQuery).WillReturnError(dbErr)

	err := NewCardEventRepository(db).Insert(context.Background(), cardEventBatch())

	require.ErrorIs(t, err, dbErr)
	require.ErrorContains(t, err, "insert card events")
}

func TestCardEventRepository_Insert_Integration(t *testing.T) {
	db := newTestPool(t)
	ctx := context.Background()
	batch := cardEventBatch()

	require.NoError(t, NewCardEventRepository(db).Insert(ctx, batch))

	rows, err := db.QueryContext(ctx, `
		SELECT pointer, type, source, listing_id, event_at
		FROM card_event WHERE session_id = $1 ORDER BY id`, batch.SessionID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var got []domain.CardEvent
	for rows.Next() {
		var pointer string
		var event domain.CardEvent
		require.NoError(t, rows.Scan(&pointer, &event.Type, &event.Source, &event.ListingID, &event.At))
		require.Equal(t, "mouse", pointer)
		event.At = event.At.UTC()
		got = append(got, event)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, batch.Events, got)

	_, err = db.ExecContext(ctx, `
		INSERT INTO card_event (session_id, pointer, type, source, listing_id, event_at)
		VALUES ($1, 'mouse', 'scroll', 'home', 1, now())`, batch.SessionID)
	require.Error(t, err)
}

func TestCardEventRepository_DeleteOlderThan(t *testing.T) {
	db, mock := newSQLMock(t)
	before := time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)
	mock.ExpectExec(deleteOldCardEventsQuery).WithArgs(before).WillReturnResult(sqlmock.NewResult(0, 5))

	deleted, err := NewCardEventRepository(db).DeleteOlderThan(context.Background(), before)

	require.NoError(t, err)
	require.EqualValues(t, 5, deleted)
}

func TestCardEventRepository_DeleteOlderThan_WrapsError(t *testing.T) {
	db, mock := newSQLMock(t)
	dbErr := errors.New("db down")
	mock.ExpectExec(deleteOldCardEventsQuery).WillReturnError(dbErr)

	_, err := NewCardEventRepository(db).DeleteOlderThan(context.Background(), time.Now())

	require.ErrorIs(t, err, dbErr)
	require.ErrorContains(t, err, "delete old card events")
}

func TestCardEventRepository_DeleteOlderThan_Integration(t *testing.T) {
	db := newTestPool(t)
	ctx := context.Background()
	repo := NewCardEventRepository(db)
	batch := cardEventBatch()
	require.NoError(t, repo.Insert(ctx, batch))
	_, err := db.ExecContext(ctx, `UPDATE card_event SET received_at = now() - interval '100 days' WHERE listing_id = 42`)
	require.NoError(t, err)

	deleted, err := repo.DeleteOlderThan(ctx, time.Now().Add(-90*24*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 1, deleted)

	var left []int32
	rows, err := db.QueryContext(ctx, `SELECT listing_id FROM card_event WHERE session_id = $1`, batch.SessionID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int32
		require.NoError(t, rows.Scan(&id))
		left = append(left, id)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []int32{7}, left)
}
