package usecase

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

const (
	chatListSize    = 25
	chatHistorySize = 40
)

type ChatRepository interface {
	AutoReply(context.Context, int32) (domain.SellerAutoReply, error)
	SaveAutoReply(context.Context, int32, domain.SellerAutoReply) error
	List(context.Context, int32, int32, int) ([]domain.Chat, error)
	ByListing(context.Context, int32, int32) (domain.Chat, error)
	Get(context.Context, int32, int32) (domain.Chat, error)
	Messages(context.Context, int32, int32, int32, int32, int) ([]domain.ChatMessage, error)
	Start(context.Context, int32, int32, string, string) (domain.ChatSent, error)
	Send(context.Context, int32, int32, string, string) (domain.ChatSent, error)
	MarkRead(context.Context, int32, int32, int32) error
}

type ChatUsecase struct {
	chats ChatRepository
	users UserDirectory
	tx    Transactor
}

func NewChatUsecase(chats ChatRepository, users UserDirectory, tx Transactor) *ChatUsecase {
	return &ChatUsecase{chats: chats, users: users, tx: tx}
}

func (u *ChatUsecase) AutoReply(ctx context.Context, sellerID int32) (domain.SellerAutoReply, error) {
	return u.chats.AutoReply(ctx, sellerID)
}

func (u *ChatUsecase) SaveAutoReply(ctx context.Context, sellerID int32, reply domain.SellerAutoReply) (domain.SellerAutoReply, error) {
	reply.Text = strings.TrimSpace(reply.Text)
	if !utf8.ValidString(reply.Text) || strings.ContainsRune(reply.Text, 0) ||
		utf8.RuneCountInString(reply.Text) > domain.SellerAutoReplyMaxLength || (reply.Enabled && reply.Text == "") {
		return domain.SellerAutoReply{}, domain.ErrChatInvalidAutoReply
	}
	return reply, u.chats.SaveAutoReply(ctx, sellerID, reply)
}

func (u *ChatUsecase) List(ctx context.Context, userID, before int32) (domain.ChatPage, error) {
	items, err := u.chats.List(ctx, userID, before, chatListSize+1)
	if err != nil {
		return domain.ChatPage{}, err
	}
	page := domain.ChatPage{Items: items}
	if len(items) > chatListSize {
		page.Items = items[:chatListSize]
		page.NextBefore = items[chatListSize-1].LastMessageID
	}
	return page, u.fillPeers(ctx, page.Items)
}

func (u *ChatUsecase) ByListing(ctx context.Context, userID, listingID int32) (domain.Chat, error) {
	chat, err := u.chats.ByListing(ctx, userID, listingID)
	if err != nil {
		return domain.Chat{}, err
	}
	return u.fillPeer(ctx, chat)
}

func (u *ChatUsecase) History(ctx context.Context, userID, chatID, before, after int32) (domain.ChatHistory, error) {
	chat, err := u.chats.Get(ctx, userID, chatID)
	if err != nil {
		return domain.ChatHistory{}, err
	}
	items, err := u.chats.Messages(ctx, userID, chatID, before, after, chatHistorySize+1)
	if err != nil {
		return domain.ChatHistory{}, err
	}
	more := len(items) > chatHistorySize
	if more {
		items = items[:chatHistorySize]
	}
	if after == 0 {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	chat, err = u.fillPeer(ctx, chat)
	return domain.ChatHistory{Chat: chat, Items: items, HasMore: more}, err
}

func (u *ChatUsecase) Send(ctx context.Context, userID, target int32, first bool, key, text string) (domain.ChatSent, error) {
	text = strings.TrimSpace(text)
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) || text == "" || utf8.RuneCountInString(text) > 2000 {
		return domain.ChatSent{}, domain.ErrChatInvalidMessage
	}
	if !idempotencyKey.MatchString(key) {
		return domain.ChatSent{}, domain.ErrChatInvalidKey
	}
	send := u.chats.Send
	if first {
		send = u.chats.Start
	}
	var result domain.ChatSent
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = send(ctx, userID, target, key, text)
		return err
	})
	return result, err
}

func (u *ChatUsecase) MarkRead(ctx context.Context, userID, chatID, through int32) error {
	return u.chats.MarkRead(ctx, userID, chatID, through)
}

func (u *ChatUsecase) fillPeer(ctx context.Context, chat domain.Chat) (domain.Chat, error) {
	items := []domain.Chat{chat}
	err := u.fillPeers(ctx, items)
	return items[0], err
}

func (u *ChatUsecase) fillPeers(ctx context.Context, chats []domain.Chat) error {
	if len(chats) == 0 {
		return nil
	}
	ids := make([]int32, 0, len(chats))
	for _, chat := range chats {
		ids = append(ids, chat.Peer.ID)
	}
	cards, err := u.users.Users(ctx, ids)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("load chat participants: %w", err)
	}
	for i := range chats {
		card := cards[chats[i].Peer.ID]
		chats[i].Peer.FirstName, chats[i].Peer.AvatarURL = card.FirstName, card.Avatar
	}
	return nil
}
