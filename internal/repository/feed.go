package repository

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

func viewerKey(v domain.Viewer) string {
	if v.UserID > 0 {
		return "u:" + strconv.FormatInt(int64(v.UserID), 10)
	}
	if v.VisitorID != "" {
		return "v:" + strings.ToLower(v.VisitorID)
	}
	return ""
}

func (r *AdRepository) recordSearch(ctx context.Context, f domain.AdFilter, items []domain.Ad) {
	if f.Query == "" || f.CursorTime != nil || f.Offset != 0 || utf8.RuneCountInString(f.Query) > 200 {
		return
	}

	category := f.CategoryID
	term := strings.ToLower(f.Query)

	for _, item := range items {
		if category == 0 {
			category = item.CategoryID
		}
		if item.CategoryID != 0 && strings.Contains(strings.ToLower(item.Title), term) {
			category = item.CategoryID
			break
		}
	}

	recordInterest(ctx, r.pool, recordSearchQuery, viewerKey(f.Viewer), term, category)
}

func recordInterest(ctx context.Context, db DB, query, key string, args ...any) {
	if key == "" {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()

	if _, err := db.ExecContext(ctx, query, append([]any{key}, args...)...); err != nil {
		slog.WarnContext(ctx, "record feed interest", "err", err)
	}
}

func (r *AdRepository) DeleteOldInterests(ctx context.Context) error {
	_, err := r.pool.ExecContext(ctx, "DELETE FROM feed_interest WHERE occurred_at < now() - interval '30 days'")
	return err
}
