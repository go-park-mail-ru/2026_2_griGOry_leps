package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const testVisitorID = "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"

func TestListingRepository_RecordView_User(t *testing.T) {
	db, mock := newSQLMock(t)
	mock.ExpectExec(recordUserViewQuery).WithArgs(int32(7), int32(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(countListingViewsQuery).WithArgs(int32(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectExec(recordOpenQuery).
		WithArgs("u:3", int32(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	total, err := NewListingRepository(db).RecordView(context.Background(), 7, domain.Viewer{UserID: 3, VisitorID: testVisitorID})
	require.NoError(t, err)
	require.EqualValues(t, 5, total)
}

func TestListingRepository_RecordView_Guest(t *testing.T) {
	db, mock := newSQLMock(t)
	mock.ExpectExec(recordGuestViewQuery).WithArgs(int32(7), testVisitorID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(countListingViewsQuery).WithArgs(int32(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(6))
	mock.ExpectExec(recordOpenQuery).
		WithArgs("v:"+testVisitorID, int32(7)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	total, err := NewListingRepository(db).RecordView(context.Background(), 7, domain.Viewer{VisitorID: testVisitorID})
	require.NoError(t, err)
	require.EqualValues(t, 6, total)
}

func TestListingRepository_RecordView_Errors(t *testing.T) {
	failure := errors.New("db down")

	db, mock := newSQLMock(t)
	mock.ExpectExec(recordGuestViewQuery).WithArgs(int32(7), testVisitorID).WillReturnError(failure)
	_, err := NewListingRepository(db).RecordView(context.Background(), 7, domain.Viewer{VisitorID: testVisitorID})
	require.ErrorIs(t, err, failure)

	db, mock = newSQLMock(t)
	mock.ExpectExec(recordUserViewQuery).WithArgs(int32(7), int32(3)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(countListingViewsQuery).WithArgs(int32(7)).WillReturnError(failure)
	_, err = NewListingRepository(db).RecordView(context.Background(), 7, domain.Viewer{UserID: 3})
	require.ErrorIs(t, err, failure)
}

func TestListingRepository_RecordView_GuestOncePerVisitor(t *testing.T) {
	f := newSellerFixture(t)
	ctx := t.Context()
	id := f.ad(t, f.bikes, "Bike", 100, domain.AdStatusActive, 0)
	repo := NewListingRepository(f.pool)

	for range 2 {
		total, err := repo.RecordView(ctx, id, domain.Viewer{VisitorID: testVisitorID})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
	}
	total, err := repo.RecordView(ctx, id, domain.Viewer{VisitorID: "2c9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed"})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	// Вошедший пользователь считается по user_id, даже если в браузере есть гостевой ID.
	total, err = repo.RecordView(ctx, id, domain.Viewer{UserID: f.buyer, VisitorID: testVisitorID})
	require.NoError(t, err)
	require.EqualValues(t, 3, total)

	l, err := repo.Get(ctx, id, f.seller)
	require.NoError(t, err)
	require.EqualValues(t, 3, l.ViewsCount)
	require.Len(t, l.ViewsByDay, 1)
	require.EqualValues(t, 3, l.ViewsByDay[0].Count)
}
