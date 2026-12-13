-- +goose Up
CREATE INDEX price_history_ad_time_idx
    ON price_history (ad_id, changed_at, prh_id);

-- +goose Down
DROP INDEX price_history_ad_time_idx;
