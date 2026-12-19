-- +goose Up
CREATE TABLE seller_auto_reply (
    seller_id integer PRIMARY KEY,
    enabled boolean NOT NULL,
    text text NOT NULL CHECK (char_length(text) <= 500 AND (NOT enabled OR text <> ''))
);

ALTER TABLE message ADD COLUMN is_auto_reply boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX message_one_auto_reply_per_room ON message (room_id) WHERE is_auto_reply;

-- +goose Down
DROP INDEX message_one_auto_reply_per_room;
ALTER TABLE message DROP COLUMN is_auto_reply;
DROP TABLE seller_auto_reply;
