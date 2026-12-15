package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func validCardEventBatch() domain.CardEventBatch {
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	return domain.CardEventBatch{
		SessionID: "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
		Pointer:   "mouse",
		Events: []domain.CardEvent{
			{Type: "impression", Source: "home", ListingID: 42, At: at},
			{Type: "hover", Source: "category", ListingID: 42, At: at},
			{Type: "click", Source: "search", ListingID: 7, At: at},
		},
	}
}

func TestCardEventUsecase_Record_SavesValidBatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockCardEventRepository(ctrl)
	batch := validCardEventBatch()
	batch.SessionID = strings.ToUpper(batch.SessionID)
	batch.Pointer = "touch"
	for _, source := range []string{"listing", "seller", "favorites"} {
		batch.Events = append(batch.Events, domain.CardEvent{Type: "click", Source: source, ListingID: 1, At: time.Now()})
	}
	repo.EXPECT().Insert(gomock.Any(), batch).Return(nil)

	require.NoError(t, NewCardEventUsecase(repo).Record(context.Background(), batch))
}

func TestCardEventUsecase_Record_SavesUTM(t *testing.T) {
	for _, tc := range []struct {
		name string
		utm  domain.UTM
	}{
		{"все три метки", domain.UTM{Source: "yandex", Medium: "cpc", Campaign: "зимняя распродажа 2026"}},
		{"только utm_source", domain.UTM{Source: "telegram"}},
		{"100 символов", domain.UTM{Campaign: strings.Repeat("я", domain.MaxUTMLength)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockCardEventRepository(ctrl)
			batch := validCardEventBatch()
			batch.UTM = tc.utm
			repo.EXPECT().Insert(gomock.Any(), batch).Return(nil)

			require.NoError(t, NewCardEventUsecase(repo).Record(context.Background(), batch))
		})
	}
}

func TestCardEventUsecase_Record_AcceptsMaxEvents(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockCardEventRepository(ctrl)
	batch := validCardEventBatch()
	for len(batch.Events) < domain.MaxCardEvents {
		batch.Events = append(batch.Events, batch.Events[0])
	}
	repo.EXPECT().Insert(gomock.Any(), batch).Return(nil)

	require.NoError(t, NewCardEventUsecase(repo).Record(context.Background(), batch))
}

func TestCardEventUsecase_Record_RejectsInvalidBatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*domain.CardEventBatch)
	}{
		{"пустой session_id", func(b *domain.CardEventBatch) { b.SessionID = "" }},
		{"session_id не UUID", func(b *domain.CardEventBatch) { b.SessionID = "session-1" }},
		{"session_id с лишним символом", func(b *domain.CardEventBatch) { b.SessionID += "0" }},
		{"неизвестный pointer", func(b *domain.CardEventBatch) { b.Pointer = "pen" }},
		{"нет событий", func(b *domain.CardEventBatch) { b.Events = nil }},
		{"больше 20 событий", func(b *domain.CardEventBatch) {
			for len(b.Events) < 21 {
				b.Events = append(b.Events, b.Events[0])
			}
		}},
		{"неизвестный type", func(b *domain.CardEventBatch) { b.Events[1].Type = "scroll" }},
		{"неизвестный source", func(b *domain.CardEventBatch) { b.Events[2].Source = "cart" }},
		{"listing_id 0", func(b *domain.CardEventBatch) { b.Events[0].ListingID = 0 }},
		{"отрицательный listing_id", func(b *domain.CardEventBatch) { b.Events[0].ListingID = -1 }},
		{"нет времени события", func(b *domain.CardEventBatch) { b.Events[0].At = time.Time{} }},
		{"utm_source длиннее 100 символов", func(b *domain.CardEventBatch) { b.UTM.Source = strings.Repeat("я", domain.MaxUTMLength+1) }},
		{"utm_medium с управляющим символом", func(b *domain.CardEventBatch) { b.UTM.Medium = "cpc\n" }},
		{"utm_campaign не UTF-8", func(b *domain.CardEventBatch) { b.UTM.Campaign = "\xff" }},
		{"utm_source с NUL", func(b *domain.CardEventBatch) { b.UTM.Source = "a\x00b" }},
		{"utm_source с C1-символом", func(b *domain.CardEventBatch) { b.UTM.Source = "a\u0085b" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			batch := validCardEventBatch()
			tc.mutate(&batch)

			err := NewCardEventUsecase(NewMockCardEventRepository(ctrl)).Record(context.Background(), batch)

			require.ErrorIs(t, err, domain.ErrInvalidCardEvents)
		})
	}
}

func TestCardEventUsecase_Record_ReturnsRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockCardEventRepository(ctrl)
	dbErr := errors.New("db down")
	repo.EXPECT().Insert(gomock.Any(), gomock.Any()).Return(dbErr)

	err := NewCardEventUsecase(repo).Record(context.Background(), validCardEventBatch())

	require.ErrorIs(t, err, dbErr)
	require.NotErrorIs(t, err, domain.ErrInvalidCardEvents)
}

func TestCardEventUsecase_RunMaintenance_DeletesEventsOlderThan90Days(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockCardEventRepository(ctrl)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	repo.EXPECT().DeleteOlderThan(gomock.Any(), time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)).Return(int64(3), nil)

	require.NoError(t, NewCardEventUsecase(repo).RunMaintenance(context.Background(), now))
}

func TestCardEventUsecase_RunMaintenance_ReturnsRepositoryError(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMockCardEventRepository(ctrl)
	dbErr := errors.New("db down")
	repo.EXPECT().DeleteOlderThan(gomock.Any(), gomock.Any()).Return(int64(0), dbErr)

	err := NewCardEventUsecase(repo).RunMaintenance(context.Background(), time.Now())

	require.ErrorIs(t, err, dbErr)
	require.ErrorContains(t, err, "delete old card events")
}
