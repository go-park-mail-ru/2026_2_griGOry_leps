-- +goose Up
CREATE INDEX ad_user_updated_idx ON ad (user_id, updated_at DESC, id DESC);

-- +goose Down
DROP INDEX ad_user_updated_idx;
