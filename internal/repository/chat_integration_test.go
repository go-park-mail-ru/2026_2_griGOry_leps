package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/gateway"
	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/usecase"
)

func insertChatListing(t *testing.T, db *sql.DB, seller int32) int32 {
	t.Helper()
	var id int32
	require.NoError(t, db.QueryRow(`
		INSERT INTO ad (title, user_id, status, published_at, price)
		VALUES ('Велосипед', $1, 'active', now(), 2450000) RETURNING id
	`, seller).Scan(&id))
	return id
}

type chatSessions map[string]int32

func (s chatSessions) Me(_ context.Context, session string) (domain.User, error) {
	id := s[session]
	if id == 0 {
		return domain.User{}, domain.ErrSessionExpired
	}
	return domain.User{ID: id}, nil
}

func TestChatHTTPThroughGateway(t *testing.T) {
	db := newSchemaPool(t, "ads")
	listingID := insertChatListing(t, db, 2)
	ads := newJourneyAds(t, db, NewFavoritesRepository(db), chatSessions{"buyer": 1, "seller": 2, "stranger": 3})
	auth := newJourneyAuth(t)
	router, err := gateway.New(auth.URL, ads.URL, ads.URL, ads.URL, "http://localhost:5173")
	require.NoError(t, err)

	send := func(method, path, session, body, key string, withCSRF bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "session_id", Value: session})
		}
		if withCSRF {
			csrfReq := httptest.NewRequest(http.MethodGet, "/api/csrf", nil)
			csrfReq.AddCookie(&http.Cookie{Name: "session_id", Value: session})
			token := httptest.NewRecorder()
			router.ServeHTTP(token, csrfReq)
			require.Equal(t, http.StatusOK, token.Code)
			var data struct {
				Token string `json:"csrf_token"`
			}
			require.NoError(t, json.Unmarshal(token.Body.Bytes(), &data))
			require.NotEmpty(t, data.Token)
			req.Header.Set("X-CSRF-Token", data.Token)
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	path := fmt.Sprintf("/api/listings/%d/chat", listingID)
	require.Equal(t, http.StatusUnauthorized, send(http.MethodGet, "/api/chats", "", "", "", false).Code)
	preview := send(http.MethodGet, path, "buyer", "", "", false)
	require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
	require.Equal(t, "no-store", preview.Header().Get("Cache-Control"))
	require.Contains(t, preview.Body.String(), `"price":"24500.00"`)
	const settings = "/api/me/chat-auto-reply"
	const config = `{"enabled":true,"text":"  Спасибо! Отвечу вечером 🌙  "}`
	require.Equal(t, http.StatusUnauthorized, send(http.MethodGet, settings, "", "", "", false).Code)
	require.Equal(t, http.StatusForbidden, send(http.MethodPut, settings, "seller", config, "", false).Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, settings, "seller", `{"enabled":true,"text":" \n "}`, "", true).Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, settings, "seller", `{"text":"Без enabled"}`, "", true).Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPut, settings, "seller",
		fmt.Sprintf(`{"enabled":true,"text":"%s"}`, strings.Repeat("🌙", 501)), "", true).Code)
	saved := send(http.MethodPut, settings, "seller", config, "", true)
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	require.JSONEq(t, `{"enabled":true,"text":"Спасибо! Отвечу вечером 🌙"}`, saved.Body.String())
	require.JSONEq(t, saved.Body.String(), send(http.MethodGet, settings, "seller", "", "", false).Body.String())
	require.JSONEq(t, `{"enabled":false,"text":""}`, send(http.MethodGet, settings, "buyer", "", "", false).Body.String())
	const key = "a1871d22-1a25-4158-aac6-02b169a63aeb"
	const body = `{"text":"Можно посмотреть велосипед?"}`
	require.Equal(t, http.StatusForbidden, send(http.MethodPost, path, "buyer", body, key, false).Code)
	sent := send(http.MethodPost, path, "buyer", body, key, true)
	require.Equal(t, http.StatusOK, sent.Code, sent.Body.String())
	var result domain.ChatSent
	require.NoError(t, json.Unmarshal(sent.Body.Bytes(), &result))
	require.Positive(t, result.ChatID)
	require.Equal(t, int32(1), result.Message.SenderID)
	history := fmt.Sprintf("/api/chats/%d/messages", result.ChatID)
	sellerView := send(http.MethodGet, history, "seller", "", "", false)
	require.Equal(t, http.StatusOK, sellerView.Code, sellerView.Body.String())
	require.Contains(t, sellerView.Body.String(), "Можно посмотреть велосипед?")
	require.Equal(t, http.StatusNotFound, send(http.MethodGet, history, "stranger", "", "", false).Code)
	var thread struct {
		Items []domain.ChatMessage `json:"items"`
		Chat  struct {
			UnreadCount int `json:"unread_count"`
		} `json:"chat"`
	}
	require.NoError(t, json.Unmarshal(sellerView.Body.Bytes(), &thread))
	require.Len(t, thread.Items, 2)
	require.Equal(t, result.Message, thread.Items[0])
	require.True(t, thread.Items[1].IsAutoReply)
	require.Equal(t, int32(2), thread.Items[1].SenderID)
	require.Equal(t, "Спасибо! Отвечу вечером 🌙", thread.Items[1].Text)
	require.Equal(t, 1, thread.Chat.UnreadCount)
	buyerView := send(http.MethodGet, history, "buyer", "", "", false)
	require.Equal(t, http.StatusOK, buyerView.Code, buyerView.Body.String())
	require.NoError(t, json.Unmarshal(buyerView.Body.Bytes(), &thread))
	require.Equal(t, 1, thread.Chat.UnreadCount)
	require.JSONEq(t, sent.Body.String(), send(http.MethodPost, path, "buyer", body, key, true).Body.String())

}

func TestChatLifecycle(t *testing.T) {
	db := newSchemaPool(t, "ads")
	ctx := context.Background()
	const buyer, seller, stranger int32 = 1, 2, 3
	const firstKey = "1b81d3e2-90fb-4cac-a927-37d763408b27"
	const replyKey = "2b81d3e2-90fb-4cac-a927-37d763408b27"
	uc := usecase.NewChatUsecase(NewChatRepository(db), emptyDirectory{}, NewTransactor(db))
	listingID := insertChatListing(t, db, seller)

	preview, err := uc.ByListing(ctx, buyer, listingID)
	require.NoError(t, err)
	require.Zero(t, preview.ID)
	require.Equal(t, seller, preview.Peer.ID)
	require.True(t, preview.CanSend)
	before, err := uc.List(ctx, seller, 0)
	require.NoError(t, err)
	require.Empty(t, before.Items)
	_, err = uc.Send(ctx, seller, listingID, true, firstKey, "Сам себе")
	require.ErrorIs(t, err, domain.ErrChatUnavailable)
	_, err = uc.Send(ctx, buyer, listingID, true, firstKey, " \n ")
	require.ErrorIs(t, err, domain.ErrChatInvalidMessage)

	// A repeated first send can arrive concurrently after a network timeout.
	type outcome struct {
		sent domain.ChatSent
		err  error
	}
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			sent, err := uc.Send(ctx, buyer, listingID, true, firstKey, "  Ещё в продаже?  ")
			results <- outcome{sent, err}
		}()
	}
	first, duplicate := <-results, <-results
	require.NoError(t, first.err)
	require.NoError(t, duplicate.err)
	require.Equal(t, first.sent, duplicate.sent)
	chatID := first.sent.ChatID
	require.Positive(t, chatID)
	require.Equal(t, "Ещё в продаже?", first.sent.Message.Text)
	_, err = uc.Send(ctx, buyer, chatID, false, firstKey, "Другой текст")
	require.ErrorIs(t, err, domain.ErrChatKeyConflict)

	sellerPage, err := uc.List(ctx, seller, 0)
	require.NoError(t, err)
	require.Len(t, sellerPage.Items, 1)
	require.Equal(t, 1, sellerPage.Items[0].UnreadCount)
	_, err = uc.History(ctx, stranger, chatID, 0, 0)
	require.ErrorIs(t, err, domain.ErrChatNotFound)
	_, err = uc.Send(ctx, stranger, chatID, false, replyKey, "Не участник")
	require.ErrorIs(t, err, domain.ErrChatNotFound)
	require.ErrorIs(t, uc.MarkRead(ctx, stranger, chatID, first.sent.Message.ID), domain.ErrChatNotFound)

	reply, err := uc.Send(ctx, seller, chatID, false, replyKey, "Да, в продаже")
	require.NoError(t, err)
	require.NoError(t, uc.MarkRead(ctx, seller, chatID, first.sent.Message.ID))
	updated, err := uc.List(ctx, seller, 0)
	require.NoError(t, err)
	require.Zero(t, updated.Items[0].UnreadCount)
	reopened, err := uc.ByListing(ctx, buyer, listingID)
	require.NoError(t, err)
	require.Equal(t, chatID, reopened.ID)
	require.Equal(t, 1, reopened.UnreadCount)
	history, err := uc.History(ctx, buyer, chatID, 0, first.sent.Message.ID)
	require.NoError(t, err)
	require.Equal(t, []domain.ChatMessage{reply.Message}, history.Items)
	older, err := uc.History(ctx, buyer, chatID, reply.Message.ID, 0)
	require.NoError(t, err)
	require.Equal(t, []domain.ChatMessage{first.sent.Message}, older.Items)

	_, err = db.ExecContext(ctx, `UPDATE ad SET status = 'closed' WHERE id = $1`, listingID)
	require.NoError(t, err)
	closed, err := uc.ByListing(ctx, buyer, listingID)
	require.NoError(t, err)
	require.True(t, closed.CanSend)
	require.Equal(t, "closed", closed.Listing.Status)
	_, err = uc.Send(ctx, stranger, listingID, true, replyKey, "Первое после закрытия")
	require.ErrorIs(t, err, domain.ErrChatUnavailable)

	_, err = db.ExecContext(ctx, `UPDATE ad SET status = 'moderation', title = 'Новая версия' WHERE id = $1`, listingID)
	require.NoError(t, err)
	hidden, err := uc.ByListing(ctx, buyer, listingID)
	require.NoError(t, err)
	require.False(t, hidden.CanSend)
	require.Nil(t, hidden.Listing.ID)
	require.Equal(t, "Велосипед", hidden.Listing.Title)
	_, err = db.ExecContext(ctx, `DELETE FROM ad WHERE id = $1`, listingID)
	require.NoError(t, err)
	deleted, err := uc.History(ctx, seller, chatID, 0, 0)
	require.NoError(t, err)
	require.False(t, deleted.Chat.CanSend)
	require.Len(t, deleted.Items, 2)
	require.Equal(t, "Велосипед", deleted.Chat.Listing.Title)
	replayed, err := uc.Send(ctx, buyer, listingID, true, firstKey, "Ещё в продаже?")
	require.NoError(t, err)
	require.Equal(t, first.sent, replayed)
	_, err = uc.Send(ctx, buyer, chatID, false, replyKey, "После удаления")
	require.ErrorIs(t, err, domain.ErrChatUnavailable)
}

func TestSellerAutoReplyAcrossChats(t *testing.T) {
	db := newSchemaPool(t, "ads")
	ctx := t.Context()
	const buyer, seller, otherBuyer int32 = 1, 2, 3
	const firstKey = "1b81d3e2-90fb-4cac-a927-37d763408b27"
	const secondKey = "2b81d3e2-90fb-4cac-a927-37d763408b27"
	uc := usecase.NewChatUsecase(NewChatRepository(db), emptyDirectory{}, NewTransactor(db))
	listingID := insertChatListing(t, db, seller)

	first, err := uc.Send(ctx, buyer, listingID, true, firstKey, "Диалог до включения")
	require.NoError(t, err)
	config := domain.SellerAutoReply{Enabled: true, Text: "Отвечу вечером"}
	_, err = uc.SaveAutoReply(ctx, seller, config)
	require.NoError(t, err)
	_, err = uc.Send(ctx, buyer, first.ChatID, false, secondKey, "Снова пишу")
	require.NoError(t, err)
	history, err := uc.History(ctx, buyer, first.ChatID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 2)
	for _, m := range history.Items {
		require.False(t, m.IsAutoReply)
	}

	type outcome struct {
		sent domain.ChatSent
		err  error
	}
	outcomes := make(chan outcome, 2)
	for _, key := range []string{firstKey, secondKey} {
		go func() {
			sent, err := uc.Send(ctx, otherBuyer, listingID, true, key, "Новое сообщение")
			outcomes <- outcome{sent, err}
		}()
	}
	a, b := <-outcomes, <-outcomes
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	require.Equal(t, a.sent.ChatID, b.sent.ChatID)
	history, err = uc.History(ctx, otherBuyer, a.sent.ChatID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 3)
	require.False(t, history.Items[0].IsAutoReply)
	require.True(t, history.Items[1].IsAutoReply)
	require.False(t, history.Items[2].IsAutoReply)
	require.Equal(t, config.Text, history.Items[1].Text)

	nextListing := insertChatListing(t, db, seller)
	config.Text = "Другой текст"
	_, err = uc.SaveAutoReply(ctx, seller, config)
	require.NoError(t, err)
	next, err := uc.Send(ctx, otherBuyer, nextListing, true, firstKey, "Другое объявление")
	require.NoError(t, err)
	history, err = uc.History(ctx, otherBuyer, next.ChatID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 2)
	require.Equal(t, config.Text, history.Items[1].Text)
	history, err = uc.History(ctx, otherBuyer, a.sent.ChatID, 0, 0)
	require.NoError(t, err)
	require.Equal(t, "Отвечу вечером", history.Items[1].Text)

	config.Enabled = false
	saved, err := uc.SaveAutoReply(ctx, seller, config)
	require.NoError(t, err)
	require.Equal(t, config, saved)
	disabled, err := uc.Send(ctx, buyer, nextListing, true, firstKey, "Новый диалог при выключенном автоответе")
	require.NoError(t, err)
	history, err = uc.History(ctx, buyer, disabled.ChatID, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []domain.ChatMessage{disabled.Message}, history.Items)
}

func TestPurchaseNoticeInChat(t *testing.T) {
	db := newSchemaPool(t, "ads")
	ctx := t.Context()
	const buyer, seller int32 = 1, 2
	const key = "1b81d3e2-90fb-4cac-a927-37d763408b27"
	repo := NewChatRepository(db)
	tx := NewTransactor(db)
	uc := usecase.NewChatUsecase(repo, emptyDirectory{}, tx)
	_, err := uc.SaveAutoReply(ctx, seller, domain.SellerAutoReply{Enabled: true, Text: "Отвечу вечером"})
	require.NoError(t, err)
	fresh := insertChatListing(t, db, seller)
	talked := insertChatListing(t, db, seller)
	legacy := insertChatListing(t, db, seller)
	existing, err := uc.Send(ctx, buyer, talked, true, key, "Ещё в продаже?")
	require.NoError(t, err)
	var legacyRoom int32
	require.NoError(t, db.QueryRow(`INSERT INTO conversation(ad_id, buyer_id, seller_id) VALUES ($1, $2, $3) RETURNING room_id`,
		legacy, buyer, seller).Scan(&legacyRoom))
	_, err = db.Exec(`UPDATE ad SET status = 'sold' WHERE id = ANY($1)`, []int32{fresh, talked, legacy})
	require.NoError(t, err)

	notices := []domain.PurchaseNotice{
		{ListingID: fresh, SellerID: seller, Text: "Оплатил(а) заказ № 10007. Получение: курьером"},
		{ListingID: talked, SellerID: seller, Text: "Оплатил(а) заказ № 10007. Получение: самовывоз"},
		{ListingID: legacy, SellerID: seller, Text: "Оплатил(а) заказ № 10007. Получение: в пункт выдачи"},
	}
	for range 2 {
		require.NoError(t, tx.WithinTx(ctx, func(ctx context.Context) error {
			return repo.NotifyPurchase(ctx, 7, buyer, notices)
		}))
	}

	var rooms int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM conversation WHERE buyer_id = $1`, buyer).Scan(&rooms))
	require.Equal(t, 3, rooms)
	freshChat, err := uc.ByListing(ctx, buyer, fresh)
	require.NoError(t, err)
	require.Positive(t, freshChat.ID)
	sellerPage, err := uc.List(ctx, seller, 0)
	require.NoError(t, err)
	require.Len(t, sellerPage.Items, 3)
	found := false
	for _, chat := range sellerPage.Items {
		if chat.ID == freshChat.ID {
			found = true
			require.Equal(t, notices[0].Text, chat.LastMessage)
			require.Equal(t, buyer, chat.LastSenderID)
			require.Equal(t, 1, chat.UnreadCount)
		}
	}
	require.True(t, found)
	listings := NewListingRepository(db)
	contacts := func(id int32) int64 {
		listing, err := listings.Get(ctx, id, seller)
		require.NoError(t, err)
		return listing.Activity.Contacts
	}
	require.Zero(t, contacts(fresh))
	require.EqualValues(t, 1, contacts(talked))

	history, err := uc.History(ctx, buyer, existing.ChatID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 3)
	require.Equal(t, "Ещё в продаже?", history.Items[0].Text)
	require.True(t, history.Items[1].IsAutoReply)
	require.Equal(t, notices[1].Text, history.Items[2].Text)
	require.Equal(t, buyer, history.Items[2].SenderID)

	history, err = uc.History(ctx, buyer, legacyRoom, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	require.Equal(t, notices[2].Text, history.Items[0].Text)

	history, err = uc.History(ctx, buyer, freshChat.ID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 1)
	require.False(t, history.Items[0].IsAutoReply)

	_, err = uc.Send(ctx, buyer, freshChat.ID, false, key, "Когда можно забрать?")
	require.NoError(t, err)
	history, err = uc.History(ctx, buyer, freshChat.ID, 0, 0)
	require.NoError(t, err)
	require.Len(t, history.Items, 3)
	require.False(t, history.Items[1].IsAutoReply)
	require.True(t, history.Items[2].IsAutoReply)
	require.Equal(t, "Отвечу вечером", history.Items[2].Text)
	require.EqualValues(t, 1, contacts(fresh))
}
