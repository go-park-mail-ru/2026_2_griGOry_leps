package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type ChatRepository struct{ db DB }

func NewChatRepository(db DB) *ChatRepository { return &ChatRepository{db: db} }

const publicChatAd = "(a.status = 'active' OR (a.status IN ('closed', 'sold') AND a.published_at IS NOT NULL))"

const chatSummary = `
	SELECT c.room_id, CASE WHEN c.buyer_id = $1 THEN c.seller_id ELSE c.buyer_id END,
	       CASE WHEN ` + publicChatAd + ` THEN a.id END,
	       COALESCE(CASE WHEN ` + publicChatAd + ` THEN a.title END, c.listing_title, ''),
	       COALESCE(CASE WHEN ` + publicChatAd + ` THEN a.status END, 'unavailable'),
	       CASE WHEN ` + publicChatAd + ` THEN a.price END,
	       COALESCE(CASE WHEN ` + publicChatAd + ` THEN (
	           SELECT image.url FROM ad_image image WHERE image.ad_id = a.id ORDER BY image.position LIMIT 1
	       ) END, ''),
	       COALESCE(CASE WHEN ` + publicChatAd + ` THEN a.is_free END, false),
	       COALESCE(` + publicChatAd + `, false),
	       (SELECT count(*) FROM message unread
	        WHERE unread.room_id = c.room_id AND unread.sender_id <> $1 AND unread.status <> 'read'),
	       COALESCE(last.text, ''), COALESCE(last.message_id, 0), COALESCE(last.sender_id, 0), last.sent_at
	FROM conversation c
	LEFT JOIN ad a ON a.id = c.ad_id
	LEFT JOIN LATERAL (
	    SELECT text, message_id, sender_id, sent_at FROM message
	    WHERE room_id = c.room_id ORDER BY message_id DESC LIMIT 1
	) last ON true
	WHERE $1 IN (c.buyer_id, c.seller_id) AND c.seller_id <> c.buyer_id
`

func scanChat(row scanner) (domain.Chat, error) {
	var chat domain.Chat
	err := row.Scan(&chat.ID, &chat.Peer.ID, &chat.Listing.ID, &chat.Listing.Title, &chat.Listing.Status,
		&chat.Listing.Price, &chat.Listing.ImageURL, &chat.Listing.IsFree, &chat.CanSend, &chat.UnreadCount, &chat.LastMessage,
		&chat.LastMessageID, &chat.LastSenderID, &chat.LastMessageAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Chat{}, domain.ErrChatNotFound
	}
	if err != nil {
		return domain.Chat{}, fmt.Errorf("scan chat: %w", err)
	}
	return chat, nil
}

func (r *ChatRepository) AutoReply(ctx context.Context, sellerID int32) (domain.SellerAutoReply, error) {
	var reply domain.SellerAutoReply
	err := conn(ctx, r.db).QueryRowContext(ctx, `
		SELECT enabled, text FROM seller_auto_reply WHERE seller_id = $1
	`, sellerID).Scan(&reply.Enabled, &reply.Text)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return domain.SellerAutoReply{}, fmt.Errorf("get seller auto reply: %w", err)
	}
	return reply, nil
}

func (r *ChatRepository) SaveAutoReply(ctx context.Context, sellerID int32, reply domain.SellerAutoReply) error {
	_, err := conn(ctx, r.db).ExecContext(ctx, `
		INSERT INTO seller_auto_reply (seller_id, enabled, text) VALUES ($1, $2, $3)
		ON CONFLICT (seller_id) DO UPDATE SET enabled = EXCLUDED.enabled, text = EXCLUDED.text
	`, sellerID, reply.Enabled, reply.Text)
	if err != nil {
		return fmt.Errorf("save seller auto reply: %w", err)
	}
	return nil
}

func (r *ChatRepository) List(ctx context.Context, userID, before int32, limit int) ([]domain.Chat, error) {
	const query = chatSummary + `
		AND last.message_id IS NOT NULL AND ($2 = 0 OR last.message_id < $2)
		ORDER BY last.message_id DESC LIMIT $3
	`
	rows, err := conn(ctx, r.db).QueryContext(ctx, query, userID, before, limit)
	if err != nil {
		return nil, fmt.Errorf("list chats: %w", err)
	}
	defer rows.Close()
	items := make([]domain.Chat, 0, limit)
	for rows.Next() {
		chat, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, chat)
	}
	return items, rows.Err()
}

func (r *ChatRepository) Get(ctx context.Context, userID, chatID int32) (domain.Chat, error) {
	return scanChat(conn(ctx, r.db).QueryRowContext(ctx, chatSummary+" AND c.room_id = $2", userID, chatID))
}

func (r *ChatRepository) chatIDByListing(ctx context.Context, userID, listingID int32) (int32, error) {
	const query = `
		SELECT room_id FROM conversation
		WHERE buyer_id = $1 AND (original_ad_id = $2 OR ad_id = $2)
		  AND seller_id <> buyer_id
		ORDER BY EXISTS (SELECT 1 FROM message WHERE room_id = conversation.room_id) DESC, room_id
		LIMIT 1
	`
	var id int32
	err := conn(ctx, r.db).QueryRowContext(ctx, query, userID, listingID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find chat by listing: %w", err)
	}
	return id, nil
}

func (r *ChatRepository) ByListing(ctx context.Context, userID, listingID int32) (domain.Chat, error) {
	id, err := r.chatIDByListing(ctx, userID, listingID)
	if err != nil {
		return domain.Chat{}, err
	}
	if id != 0 {
		return r.Get(ctx, userID, id)
	}
	const query = `
		SELECT a.user_id, a.title, a.status, a.price, a.is_free,
		       COALESCE((SELECT image.url FROM ad_image image
		                 WHERE image.ad_id = a.id ORDER BY image.position LIMIT 1), '')
		FROM ad a WHERE a.id = $1 AND ` + publicChatAd
	chat := domain.Chat{Listing: domain.ChatListing{ID: &listingID}, CanSend: true}
	err = conn(ctx, r.db).QueryRowContext(ctx, query, listingID).
		Scan(&chat.Peer.ID, &chat.Listing.Title, &chat.Listing.Status, &chat.Listing.Price, &chat.Listing.IsFree, &chat.Listing.ImageURL)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Chat{}, domain.ErrChatNotFound
	}
	if err != nil {
		return domain.Chat{}, fmt.Errorf("preview chat: %w", err)
	}
	if chat.Peer.ID == userID || chat.Listing.Status != "active" {
		return domain.Chat{}, domain.ErrChatUnavailable
	}
	return chat, nil
}

func (r *ChatRepository) Messages(ctx context.Context, userID, chatID, before, after int32, limit int) ([]domain.ChatMessage, error) {
	query := `
		SELECT m.message_id, m.sender_id, m.text, m.sent_at, m.is_auto_reply
		FROM message m JOIN conversation c ON c.room_id = m.room_id
		WHERE m.room_id = $2 AND $1 IN (c.buyer_id, c.seller_id) AND c.buyer_id <> c.seller_id
	`
	cursor := before
	if after > 0 {
		query += " AND m.message_id > $3 ORDER BY m.message_id LIMIT $4"
		cursor = after
	} else {
		query += " AND ($3 = 0 OR m.message_id < $3) ORDER BY m.message_id DESC LIMIT $4"
	}
	rows, err := conn(ctx, r.db).QueryContext(ctx, query, userID, chatID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("list chat messages: %w", err)
	}
	defer rows.Close()
	items := make([]domain.ChatMessage, 0, limit)
	for rows.Next() {
		var m domain.ChatMessage
		if err := rows.Scan(&m.ID, &m.SenderID, &m.Text, &m.SentAt, &m.IsAutoReply); err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (r *ChatRepository) Start(ctx context.Context, userID, listingID int32, key, text string) (domain.ChatSent, error) {
	db := conn(ctx, r.db)
	var seller int32
	var status, title string
	var published bool
	listingErr := db.QueryRowContext(ctx, `
		SELECT user_id, status, title, published_at IS NOT NULL FROM ad WHERE id = $1 FOR NO KEY UPDATE
	`, listingID).Scan(&seller, &status, &title, &published)
	if listingErr != nil && !errors.Is(listingErr, sql.ErrNoRows) {
		return domain.ChatSent{}, fmt.Errorf("lock listing for chat: %w", listingErr)
	}
	id, err := r.chatIDByListing(ctx, userID, listingID)
	if err != nil {
		return domain.ChatSent{}, err
	}
	if id != 0 {
		return r.Send(ctx, userID, id, key, text)
	}
	if listingErr != nil || (status != "active" && !((status == "closed" || status == "sold") && published)) {
		return domain.ChatSent{}, domain.ErrChatNotFound
	}
	if seller == userID || status != "active" {
		return domain.ChatSent{}, domain.ErrChatUnavailable
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO conversation(ad_id, original_ad_id, buyer_id, seller_id, listing_title)
		VALUES ($1, $1, $2, $3, $4) RETURNING room_id
	`, listingID, userID, seller, title).Scan(&id); err != nil {
		return domain.ChatSent{}, fmt.Errorf("create chat: %w", err)
	}
	return insertChatMessage(ctx, db, id, userID, key, text)
}

func (r *ChatRepository) Send(ctx context.Context, userID, chatID int32, key, text string) (domain.ChatSent, error) {
	db := conn(ctx, r.db)
	const room = `
		SELECT ad_id FROM conversation
		WHERE room_id = $1 AND $2 IN (buyer_id, seller_id) AND buyer_id <> seller_id
	`
	var adID *int32
	if err := db.QueryRowContext(ctx, room, chatID, userID).Scan(&adID); err != nil {
		return domain.ChatSent{}, chatSendError("find chat", err)
	}
	// Acquire the listing lock before locking the room, in the same order as
	// listing deletion and the first-message path.
	var allowed bool
	if adID != nil {
		err := db.QueryRowContext(ctx, "SELECT "+publicChatAd+" FROM ad a WHERE a.id = $1 FOR SHARE",
			*adID).Scan(&allowed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.ChatSent{}, fmt.Errorf("check listing for chat: %w", err)
		}
	}
	if err := db.QueryRowContext(ctx, room+" FOR UPDATE", chatID, userID).Scan(&adID); err != nil {
		return domain.ChatSent{}, chatSendError("lock chat", err)
	}
	// A repeated request can still recover its original result after the listing was removed.
	result := domain.ChatSent{ChatID: chatID}
	m := &result.Message
	err := db.QueryRowContext(ctx, `
		SELECT message_id, sender_id, text, sent_at FROM message
		WHERE room_id = $1 AND sender_id = $2 AND request_key = $3
	`, chatID, userID, key).Scan(&m.ID, &m.SenderID, &m.Text, &m.SentAt)
	if err == nil {
		if m.Text != text {
			return domain.ChatSent{}, domain.ErrChatKeyConflict
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.ChatSent{}, fmt.Errorf("look up sent message: %w", err)
	}
	if !allowed || adID == nil {
		return domain.ChatSent{}, domain.ErrChatUnavailable
	}
	return insertChatMessage(ctx, db, chatID, userID, key, text)
}

func chatSendError(op string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrChatNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

// Start and Send serialize writes to a room. The INSERTs share a snapshot,
// so the first-buyer-message check sees only messages that were already stored.
func insertChatMessage(ctx context.Context, db DB, chatID, userID int32, key, text string) (domain.ChatSent, error) {
	result := domain.ChatSent{ChatID: chatID}
	m := &result.Message
	err := db.QueryRowContext(ctx, `
		WITH sent AS (
		    INSERT INTO message(room_id, sender_id, request_key, text, sent_at)
		    VALUES ($1, $2, $3, $4, clock_timestamp())
		    RETURNING message_id, room_id, sender_id, text, sent_at
		), auto_reply AS (
		    INSERT INTO message(room_id, sender_id, text, is_auto_reply, sent_at)
		    SELECT c.room_id, c.seller_id, s.text, true, GREATEST(clock_timestamp(), sent.sent_at)
		    FROM sent
		    JOIN conversation c ON c.room_id = sent.room_id AND c.buyer_id = sent.sender_id
		    JOIN seller_auto_reply s ON s.seller_id = c.seller_id AND s.enabled
		    WHERE NOT EXISTS (
		        SELECT 1 FROM message previous
		        WHERE previous.room_id = c.room_id AND previous.sender_id = c.buyer_id
		          AND NOT previous.is_purchase_notice
		    )
		)
		SELECT message_id, sender_id, text, sent_at FROM sent
	`, chatID, userID, key, text).Scan(&m.ID, &m.SenderID, &m.Text, &m.SentAt)
	if err != nil {
		return domain.ChatSent{}, fmt.Errorf("save chat message: %w", err)
	}
	return result, nil
}

func (r *ChatRepository) NotifyPurchase(ctx context.Context, orderID, buyerID int32, notices []domain.PurchaseNotice) error {
	db := conn(ctx, r.db)
	for _, notice := range notices {
		id, err := r.chatIDByListing(ctx, buyerID, notice.ListingID)
		if err != nil {
			return fmt.Errorf("notify purchase: %w", err)
		}
		if id == 0 {
			err := db.QueryRowContext(ctx, `
				INSERT INTO conversation(ad_id, original_ad_id, buyer_id, seller_id, listing_title)
				SELECT id, id, $2, $3, title FROM ad WHERE id = $1
				RETURNING room_id
			`, notice.ListingID, buyerID, notice.SellerID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("notify purchase: create chat: %w", err)
			}
		}
		_, err = db.ExecContext(ctx, `
			INSERT INTO message(room_id, sender_id, request_key, text, is_purchase_notice, sent_at)
			VALUES ($1, $2, $3, $4, true, clock_timestamp())
			ON CONFLICT (room_id, sender_id, request_key) WHERE request_key IS NOT NULL DO NOTHING
		`, id, buyerID, fmt.Sprintf("order-%d-%d", orderID, notice.ListingID), notice.Text)
		if err != nil {
			return fmt.Errorf("notify purchase: save message: %w", err)
		}
	}
	return nil
}

func (r *ChatRepository) MarkRead(ctx context.Context, userID, chatID, through int32) error {
	const query = `
		WITH allowed AS (
		    SELECT c.room_id FROM conversation c
		    WHERE c.room_id = $2 AND $1 IN (c.buyer_id, c.seller_id) AND c.buyer_id <> c.seller_id
		      AND EXISTS (SELECT 1 FROM message m WHERE m.room_id = c.room_id AND m.message_id = $3)
		), marked AS (
		    UPDATE message m SET status = 'read' FROM allowed a
		    WHERE m.room_id = a.room_id AND m.message_id <= $3 AND m.sender_id <> $1 AND m.status <> 'read'
		)
		SELECT EXISTS (SELECT 1 FROM allowed)
	`
	var allowed bool
	err := conn(ctx, r.db).QueryRowContext(ctx, query, userID, chatID, through).Scan(&allowed)
	if err != nil {
		return fmt.Errorf("mark chat messages read: %w", err)
	}
	if !allowed {
		return domain.ErrChatNotFound
	}
	return nil
}
