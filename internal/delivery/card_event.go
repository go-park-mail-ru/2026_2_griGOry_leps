package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const maxCardEventsBodyBytes = 16 << 10

type cardEventsRequest struct {
	SessionID   string `json:"session_id"`
	Pointer     string `json:"pointer"`
	UTMSource   string `json:"utm_source"`
	UTMMedium   string `json:"utm_medium"`
	UTMCampaign string `json:"utm_campaign"`
	Events      []struct {
		Type      string `json:"type"`
		ListingID int32  `json:"listing_id"`
		Source    string `json:"source"`
		At        string `json:"at"`
	} `json:"events"`
}

type CardEventHandler struct {
	events CardEventUsecase
}

func NewCardEventHandler(events CardEventUsecase) *CardEventHandler {
	return &CardEventHandler{events: events}
}

func (h *CardEventHandler) Record(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	batch, ok := decodeCardEvents(w, r)
	if !ok {
		writeError(ctx, w, http.StatusBadRequest, domain.ErrInvalidCardEvents.Error())
		return
	}

	if err := h.events.Record(ctx, batch); err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidCardEvents):
			writeError(ctx, w, http.StatusBadRequest, err.Error())
		case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		default:
			slog.ErrorContext(ctx, "record card events", "err", err)
			writeError(ctx, w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	for _, event := range batch.Events {
		cardEventsTotal.WithLabelValues(event.Type, event.Source, batch.Pointer).Inc()
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeCardEvents(w http.ResponseWriter, r *http.Request) (domain.CardEventBatch, bool) {
	var req cardEventsRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCardEventsBodyBytes))
	if err := dec.Decode(&req); err != nil || !errors.Is(dec.Decode(&struct{}{}), io.EOF) {
		return domain.CardEventBatch{}, false
	}

	batch := domain.CardEventBatch{
		SessionID: req.SessionID,
		Pointer:   req.Pointer,
		UTM:       domain.UTM{Source: req.UTMSource, Medium: req.UTMMedium, Campaign: req.UTMCampaign},
		Events:    make([]domain.CardEvent, 0, len(req.Events)),
	}
	for _, event := range req.Events {
		at, err := time.Parse(time.RFC3339Nano, event.At)
		if err != nil {
			return domain.CardEventBatch{}, false
		}
		batch.Events = append(batch.Events, domain.CardEvent{Type: event.Type, Source: event.Source, ListingID: event.ListingID, At: at.UTC()})
	}
	return batch, true
}
