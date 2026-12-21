package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type chatJSONStub struct {
	chatUsecase
	price  *int64
	avatar string
}

func (s chatJSONStub) SaveAutoReply(_ context.Context, _ int32, reply domain.SellerAutoReply) (domain.SellerAutoReply, error) {
	return reply, nil
}

func (s chatJSONStub) History(context.Context, int32, int32, int32, int32) (domain.ChatHistory, error) {
	return domain.ChatHistory{
		Chat:    domain.Chat{ID: 7, Peer: domain.ChatUser{AvatarURL: s.avatar}, Listing: domain.ChatListing{Price: s.price}},
		Items:   []domain.ChatMessage{},
		HasMore: true,
	}, nil
}

func TestChatSaveAutoReplyJSON(t *testing.T) {
	h := NewChatHandler(chatJSONStub{})
	for _, tc := range []struct {
		body string
		code int
		want string
	}{
		{`{"Enabled":false,"text":""}`, 200, `{"enabled":false,"text":""}`},
		{`{"text":""}`, 400, `{"error":"enabled and text are required"}`},
		{`{"enabled":true,"text":null}`, 400, `{"error":"enabled and text are required"}`},
		{`{"enabled":true,"text":42}`, 400, `{"error":"invalid request body"}`},
	} {
		r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		h.SaveAutoReply(w, r)
		require.Equal(t, tc.code, w.Code, tc.body)
		require.JSONEq(t, tc.want, w.Body.String(), tc.body)
	}
}

func TestChatHistoryJSON(t *testing.T) {
	price := int64(12345)
	for _, tc := range []struct {
		price *int64
		want  string
	}{
		{&price, `"123.45"`},
		{nil, "null"},
	} {
		h := NewChatHandler(chatJSONStub{price: tc.price})
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r = mux.SetURLVars(r, map[string]string{"chat_id": "7"})
		w := httptest.NewRecorder()
		h.History(w, r)
		require.Equal(t, http.StatusOK, w.Code)
		require.JSONEq(t, `{
			"chat": {
				"id":7, "peer":{"id":0,"first_name":"","avatar_url":""},
				"listing":{"id":null,"title":"","status":"","price":`+tc.want+`,"image_url":"","is_free":false},
				"can_send":false,"unread_count":0,"last_message":"","last_message_id":0,
				"last_sender_id":0,"last_message_at":null
			},
			"items":[], "has_more":true
		}`, w.Body.String())
	}
}

func TestChatHistoryReturnsAvatarPath(t *testing.T) {
	h := NewChatHandler(chatJSONStub{avatar: "peer.png"})
	r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"chat_id": "7"})
	w := httptest.NewRecorder()
	h.History(w, r)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"avatar_url":"/uploads/avatars/peer.png"`)
}
