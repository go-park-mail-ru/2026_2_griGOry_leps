-- +goose Up
CREATE INDEX price_history_ad_time_idx
    ON price_history (ad_id, changed_at, prh_id);

CREATE INDEX ad_status_event_ad_time_idx
    ON ad_status_event (ad_id, changed_at, stat_id);

-- +goose Down
DROP INDEX ad_status_event_ad_time_idx;
DROP INDEX price_history_ad_time_idx;
