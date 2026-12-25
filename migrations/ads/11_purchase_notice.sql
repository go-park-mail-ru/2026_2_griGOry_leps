-- +goose Up
ALTER TABLE message ADD COLUMN is_purchase_notice boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE message DROP COLUMN is_purchase_notice;
