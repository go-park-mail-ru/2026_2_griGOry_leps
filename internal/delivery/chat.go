package delivery

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type chatUsecase interface {
	AutoReply(context.Context, int32) (domain.SellerAutoReply, error)
	SaveAutoReply(context.Context, int32, domain.SellerAutoReply) (domain.SellerAutoReply, error)
	List(context.Context, int32, int32) (domain.ChatPage, error)
	ByListing(context.Context, int32, int32) (domain.Chat, error)
	History(context.Context, int32, int32, int32, int32) (domain.ChatHistory, error)
	Send(context.Context, int32, int32, bool, string, string) (domain.ChatSent, error)
	MarkRead(context.Context, int32, int32, int32) error
}

type ChatHandler struct{ chats chatUsecase }

func NewChatHandler(chats chatUsecase) *ChatHandler { return &ChatHandler{chats: chats} }

func (h *ChatHandler) AutoReply(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	reply, err := h.chats.AutoReply(ctx, userIDFromContext(ctx))
	writeChat(w, r, reply, err)
}

func (h *ChatHandler) SaveAutoReply(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input struct {
		Enabled *bool   `json:"enabled"`
		Text    *string `json:"text"`
	}
	if !decodeJSONBody(w, r, &input) {
		return
	}
	ctx := r.Context()
	if input.Enabled == nil || input.Text == nil {
		writeError(ctx, w, http.StatusBadRequest, "enabled and text are required")
		return
	}
	reply, err := h.chats.SaveAutoReply(ctx, userIDFromContext(ctx), domain.SellerAutoReply{
		Enabled: *input.Enabled, Text: *input.Text,
	})
	writeChat(w, r, reply, err)
}

func (h *ChatHandler) List(w http.ResponseWriter, r *http.Request) {
	before, valid := chatCursor(r, "before")
	if !valid {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid cursor")
		return
	}
	page, err := h.chats.List(r.Context(), userIDFromContext(r.Context()), before)
	items := make([]chatResponse, 0, len(page.Items))
	for _, chat := range page.Items {
		items = append(items, presentChat(chat))
	}
	writeChat(w, r, struct {
		Items      []chatResponse `json:"items"`
		NextBefore int32          `json:"next_before"`
	}{items, page.NextBefore}, err)
}

func (h *ChatHandler) ByListing(w http.ResponseWriter, r *http.Request) {
	id, ok := chatPathID(w, r, "listing_id")
	if !ok {
		return
	}
	chat, err := h.chats.ByListing(r.Context(), userIDFromContext(r.Context()), id)
	writeChat(w, r, presentChat(chat), err)
}

func (h *ChatHandler) History(w http.ResponseWriter, r *http.Request) {
	id, ok := chatPathID(w, r, "chat_id")
	if !ok {
		return
	}
	before, beforeOK := chatCursor(r, "before")
	after, afterOK := chatCursor(r, "after")
	if !beforeOK || !afterOK || (before != 0 && after != 0) {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid cursor")
		return
	}
	ctx := r.Context()
	history, err := h.chats.History(ctx, userIDFromContext(ctx), id, before, after)
	writeChat(w, r, struct {
		domain.ChatHistory
		Chat chatResponse `json:"chat"`
	}{history, presentChat(history.Chat)}, err)
}

func (h *ChatHandler) Send(first bool) http.HandlerFunc {
	pathKey := "chat_id"
	if first {
		pathKey = "listing_id"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := chatPathID(w, r, pathKey)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var input struct {
			Text string `json:"text"`
		}
		if !decodeJSONBody(w, r, &input) {
			return
		}
		ctx := r.Context()
		result, err := h.chats.Send(ctx, userIDFromContext(ctx), id, first, r.Header.Get(idempotencyHeader), input.Text)
		writeChat(w, r, result, err)
	}
}

func (h *ChatHandler) MarkRead(w http.ResponseWriter, r *http.Request) {
	id, ok := chatPathID(w, r, "chat_id")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	var input struct {
		Through int32 `json:"through_message_id"`
	}
	if !decodeJSONBody(w, r, &input) {
		return
	}
	ctx := r.Context()
	if input.Through <= 0 {
		writeError(ctx, w, http.StatusBadRequest, "invalid message id")
		return
	}
	if err := h.chats.MarkRead(ctx, userIDFromContext(ctx), id, input.Through); err != nil {
		writeChat(w, r, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func chatCursor(r *http.Request, name string) (int32, bool) {
	values := r.URL.Query()[name]
	if len(values) == 0 {
		return 0, true
	}
	if len(values) != 1 {
		return 0, false
	}
	n, err := strconv.ParseInt(values[0], 10, 32)
	return int32(n), err == nil && n > 0
}

func chatPathID(w http.ResponseWriter, r *http.Request, name string) (int32, bool) {
	n, err := strconv.ParseInt(mux.Vars(r)[name], 10, 32)
	if err != nil || n <= 0 {
		writeError(r.Context(), w, http.StatusNotFound, domain.ErrChatNotFound.Error())
		return 0, false
	}
	return int32(n), true
}

func privateChat(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next(w, r)
	}
}

type chatListingResponse struct {
	domain.ChatListing
	Price *string `json:"price"`
}

type chatResponse struct {
	domain.Chat
	Listing chatListingResponse `json:"listing"`
}

func presentChat(chat domain.Chat) chatResponse {
	listing := chatListingResponse{ChatListing: chat.Listing}
	if chat.Listing.Price != nil {
		listing.Price = priceString(*chat.Listing.Price)
	}
	return chatResponse{Chat: chat, Listing: listing}
}

func writeChat(w http.ResponseWriter, r *http.Request, value any, err error) {
	ctx := r.Context()
	switch {
	case err == nil:
		writeJSON(ctx, w, http.StatusOK, value)
	case errors.Is(err, domain.ErrChatNotFound):
		writeError(ctx, w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrChatUnavailable), errors.Is(err, domain.ErrChatKeyConflict):
		writeError(ctx, w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrChatInvalidMessage), errors.Is(err, domain.ErrChatInvalidKey), errors.Is(err, domain.ErrChatInvalidAutoReply):
		writeError(ctx, w, http.StatusBadRequest, err.Error())
	default:
		slog.ErrorContext(ctx, "chat request", "err", err)
		writeError(ctx, w, http.StatusInternalServerError, "internal error")
	}
}
