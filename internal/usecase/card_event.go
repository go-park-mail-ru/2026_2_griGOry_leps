package usecase

import (
	"context"
	"fmt"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const cardEventRetention = 90 * 24 * time.Hour

var (
	cardEventSessionPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	cardEventPointers       = map[string]bool{"mouse": true, "touch": true}
	cardEventTypes          = map[string]bool{"impression": true, "hover": true, "click": true}
	cardEventSources        = map[string]bool{
		"home": true, "category": true, "search": true, "listing": true, "seller": true, "favorites": true,
	}
)

type CardEventUsecase struct {
	events CardEventRepository
}

func NewCardEventUsecase(events CardEventRepository) *CardEventUsecase {
	return &CardEventUsecase{events: events}
}

func (uc *CardEventUsecase) Record(ctx context.Context, batch domain.CardEventBatch) error {
	if !isValidCardEventBatch(batch) {
		return domain.ErrInvalidCardEvents
	}
	if err := uc.events.Insert(ctx, batch); err != nil {
		return fmt.Errorf("record card events: %w", err)
	}
	return nil
}

func (uc *CardEventUsecase) RunMaintenance(ctx context.Context, now time.Time) error {
	if _, err := uc.events.DeleteOlderThan(ctx, now.Add(-cardEventRetention)); err != nil {
		return fmt.Errorf("delete old card events: %w", err)
	}
	return nil
}

func isValidCardEventBatch(batch domain.CardEventBatch) bool {
	if !cardEventSessionPattern.MatchString(batch.SessionID) || !cardEventPointers[batch.Pointer] {
		return false
	}
	if !isValidUTM(batch.UTM.Source) || !isValidUTM(batch.UTM.Medium) || !isValidUTM(batch.UTM.Campaign) {
		return false
	}
	if len(batch.Events) == 0 || len(batch.Events) > domain.MaxCardEvents {
		return false
	}
	for _, event := range batch.Events {
		if !cardEventTypes[event.Type] || !cardEventSources[event.Source] || event.ListingID <= 0 || event.At.IsZero() {
			return false
		}
	}
	return true
}

func isValidUTM(value string) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > domain.MaxUTMLength {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
