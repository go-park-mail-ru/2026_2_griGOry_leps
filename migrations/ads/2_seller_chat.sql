-- +goose Up
-- Existing rooms retain their history. New rooms keep the original listing ID after deletion.
ALTER TABLE conversation ADD COLUMN original_ad_id integer;
ALTER TABLE conversation ADD COLUMN listing_title varchar(200);
CREATE UNIQUE INDEX conversation_buyer_original_ad ON conversation (buyer_id, original_ad_id)
    WHERE original_ad_id IS NOT NULL;
CREATE INDEX conversation_buyer_listing ON conversation (buyer_id, ad_id);
CREATE INDEX conversation_seller ON conversation (seller_id);

ALTER TABLE message ADD COLUMN request_key varchar(64);
CREATE UNIQUE INDEX message_sender_request_key ON message (room_id, sender_id, request_key)
    WHERE request_key IS NOT NULL;
CREATE INDEX message_room_history ON message (room_id, message_id DESC);
CREATE INDEX message_room_unread ON message (room_id, message_id) WHERE status <> 'read';

-- +goose Down
DROP INDEX message_room_unread;
DROP INDEX message_room_history;
DROP INDEX message_sender_request_key;
ALTER TABLE message DROP COLUMN request_key;
DROP INDEX conversation_seller;
DROP INDEX conversation_buyer_listing;
DROP INDEX conversation_buyer_original_ad;
ALTER TABLE conversation DROP COLUMN listing_title;
ALTER TABLE conversation DROP COLUMN original_ad_id;
