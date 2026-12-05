package usecase

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func TestParsePrice(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    int64
		wantErr bool
	}{
		{"integer", "1500", 150000, false},
		{"one decimal", "1500.5", 150050, false},
		{"two decimals", "1500.50", 150050, false},
		{"zero", "0", 0, false},
		{"invalid letters", "abc", 0, true},
		{"empty", "", 0, true},
		{"three decimals", "1500.123", 0, true},
		{"negative", "-100", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePrice(tt.in)
			if tt.wantErr {
				require.ErrorIs(t, err, domain.ErrInvalidPrice)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestAdUsecase_List_DefaultLimit(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: defaultAdsLimit}).Return(nil, 0, nil)
	uc := NewAdUsecase(repo)
	page, err := uc.List(context.Background(), domain.ListAdsParams{})
	require.NoError(t, err)
	require.Equal(t, defaultAdsLimit, page.Limit)
}

func TestAdUsecase_List_LimitCappedAt60(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: maxAdsLimit}).Return(nil, 0, nil)
	uc := NewAdUsecase(repo)
	page, err := uc.List(context.Background(), domain.ListAdsParams{Limit: 1000})
	require.NoError(t, err)
	require.Equal(t, maxAdsLimit, page.Limit)
}

func TestAdUsecase_List_InvalidSort(t *testing.T) {
	uc := NewAdUsecase(NewMockAdRepository(gomock.NewController(t)))
	_, err := uc.List(context.Background(), domain.ListAdsParams{Sort: "unknown"})
	require.ErrorIs(t, err, domain.ErrInvalidSort)
}

func TestAdUsecase_List_DefaultSort(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: defaultAdsLimit}).Return(nil, 0, nil)
	uc := NewAdUsecase(repo)
	_, err := uc.List(context.Background(), domain.ListAdsParams{Sort: ""})
	require.NoError(t, err)
}

func TestAdUsecase_List_InvalidPriceMin(t *testing.T) {
	uc := NewAdUsecase(NewMockAdRepository(gomock.NewController(t)))
	_, err := uc.List(context.Background(), domain.ListAdsParams{PriceMin: "abc"})
	require.ErrorIs(t, err, domain.ErrInvalidPrice)
}

func TestAdUsecase_List_InvalidPriceMax(t *testing.T) {
	uc := NewAdUsecase(NewMockAdRepository(gomock.NewController(t)))
	_, err := uc.List(context.Background(), domain.ListAdsParams{PriceMax: "abc"})
	require.ErrorIs(t, err, domain.ErrInvalidPrice)
}

func TestAdUsecase_List_PriceRangeInvalid(t *testing.T) {
	uc := NewAdUsecase(NewMockAdRepository(gomock.NewController(t)))
	_, err := uc.List(context.Background(), domain.ListAdsParams{
		PriceMin: "5000", PriceMax: "1000",
	})
	require.ErrorIs(t, err, domain.ErrInvalidPriceRange)
}

func TestAdUsecase_List_Success(t *testing.T) {
	price := int64(100000)
	ads := []domain.Ad{
		{
			ID: 1, Title: "Тест", Price: &price, CategoryID: 1, City: "Москва",
			Status: domain.AdStatusActive, CreatedAt: time.Now(),
		},
	}
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: 10}).Return(ads, len(ads), nil)
	uc := NewAdUsecase(repo)

	page, err := uc.List(context.Background(), domain.ListAdsParams{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Len(t, page.Items, 1)
	require.Equal(t, 10, page.Limit)
	require.Equal(t, 0, page.Offset)
}

func TestAdUsecase_List_CursorContinuesAfterLastItem(t *testing.T) {
	last := domain.Ad{ID: 7, CreatedAt: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: 1}).Return([]domain.Ad{last}, 2, nil)
	page, err := NewAdUsecase(repo).List(context.Background(), domain.ListAdsParams{Limit: 1})
	require.NoError(t, err)
	require.NotEmpty(t, page.NextCursor)

	parsedTime, parsedID, err := parseAdCursor(page.NextCursor)
	require.NoError(t, err)
	require.Equal(t, last.CreatedAt, parsedTime)
	require.Equal(t, last.ID, parsedID)
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{Sort: domain.AdSortNewest, Limit: 1, CursorTime: &parsedTime, CursorID: parsedID}).Return(nil, 2, nil)
	next, err := NewAdUsecase(repo).List(context.Background(), domain.ListAdsParams{Limit: 1, Cursor: page.NextCursor})
	require.NoError(t, err)
	require.Empty(t, next.NextCursor)
}

func TestAdUsecase_List_RejectsInvalidCursor(t *testing.T) {
	uc := NewAdUsecase(NewMockAdRepository(gomock.NewController(t)))
	for _, cursor := range []string{"invalid", base64.RawURLEncoding.EncodeToString([]byte("0:1"))} {
		_, err := uc.List(context.Background(), domain.ListAdsParams{Cursor: cursor})
		require.ErrorIs(t, err, domain.ErrInvalidCursor)
	}
	_, err := uc.List(context.Background(), domain.ListAdsParams{Cursor: "x", Sort: domain.AdSortPriceAsc})
	require.ErrorIs(t, err, domain.ErrInvalidCursor)
}

func TestAdUsecase_ListMine_CountsAllStatuses(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().ListByUser(gomock.Any(), domain.MyAdFilter{UserID: 7, Limit: maxAdsLimit}).Return(nil, map[string]int{domain.AdStatusActive: 3, domain.AdStatusDraft: 1}, nil)

	page, err := NewAdUsecase(repo).ListMine(context.Background(), domain.MyAdFilter{UserID: 7, Limit: 100})
	require.NoError(t, err)
	require.Equal(t, map[string]int{
		"all": 4, "draft": 1, "moderation": 0, "rejected": 0, "active": 3, "closed": 0, "sold": 0,
	}, page.Counts)
	require.Equal(t, 4, page.Total)
	require.Equal(t, maxAdsLimit, page.Limit)
}

func TestAdUsecase_ListMine_TotalByStatus(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().ListByUser(gomock.Any(), domain.MyAdFilter{Status: "draft", Limit: defaultAdsLimit}).Return(nil, map[string]int{domain.AdStatusActive: 3, domain.AdStatusDraft: 1}, nil)

	page, err := NewAdUsecase(repo).ListMine(context.Background(), domain.MyAdFilter{Status: "draft"})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Equal(t, defaultAdsLimit, page.Limit)
}

func TestAdUsecase_ListMine_InvalidStatus(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	_, err := NewAdUsecase(repo).ListMine(context.Background(), domain.MyAdFilter{Status: "deleted"})
	require.ErrorIs(t, err, domain.ErrInvalidStatus)
}

func TestAdUsecase_List_CategoryIDs(t *testing.T) {
	repo := NewMockAdRepository(gomock.NewController(t))
	repo.EXPECT().List(gomock.Any(), domain.AdFilter{
		CategoryIDs: []int32{14, 21},
		Sort:        domain.AdSortNewest,
		Limit:       defaultAdsLimit,
	}).Return(nil, 0, nil)

	_, err := NewAdUsecase(repo).List(t.Context(), domain.ListAdsParams{
		CategoryIDs: []int32{14, 21},
	})

	require.NoError(t, err)
}
