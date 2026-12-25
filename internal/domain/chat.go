package domain

import (
	"errors"
	"time"
)

const SellerAutoReplyMaxLength = 500

var (
	ErrChatInvalidAutoReply = errors.New("auto reply must contain 1 to 500 characters when enabled")
	ErrChatNotFound         = errors.New("chat not found")
	ErrChatUnavailable      = errors.New("chat unavailable")
	ErrChatInvalidMessage   = errors.New("message must contain 1 to 2000 characters")
	ErrChatInvalidKey       = errors.New("invalid idempotency key")
	ErrChatKeyConflict      = errors.New("idempotency key already used for another message")
)

type ChatUser struct {
	ID        int32  `json:"id"`
	FirstName string `json:"first_name"`
	AvatarURL string `json:"avatar_url"`
}

type ChatListing struct {
	ID       *int32 `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Price    *int64 `json:"price"`
	ImageURL string `json:"image_url"`
	IsFree   bool   `json:"is_free"`
}

type Chat struct {
	ID            int32       `json:"id"`
	Peer          ChatUser    `json:"peer"`
	Listing       ChatListing `json:"listing"`
	CanSend       bool        `json:"can_send"`
	UnreadCount   int         `json:"unread_count"`
	LastMessage   string      `json:"last_message"`
	LastMessageID int32       `json:"last_message_id"`
	LastSenderID  int32       `json:"last_sender_id"`
	LastMessageAt *time.Time  `json:"last_message_at"`
}

type SellerAutoReply struct {
	Enabled bool   `json:"enabled"`
	Text    string `json:"text"`
}

type ChatMessage struct {
	IsAutoReply bool      `json:"is_auto_reply"`
	ID          int32     `json:"id"`
	SenderID    int32     `json:"sender_id"`
	Text        string    `json:"text"`
	SentAt      time.Time `json:"sent_at"`
}

type ChatPage struct {
	Items      []Chat `json:"items"`
	NextBefore int32  `json:"next_before"`
}

type ChatHistory struct {
	Chat    Chat          `json:"chat"`
	Items   []ChatMessage `json:"items"`
	HasMore bool          `json:"has_more"`
}

type ChatSent struct {
	ChatID  int32       `json:"chat_id"`
	Message ChatMessage `json:"message"`
}

type PurchaseNotice struct {
	ListingID int32
	SellerID  int32
	Text      string
}
