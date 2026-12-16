-- +goose Up
ALTER TABLE card_event
    ADD COLUMN utm_source   text CHECK (char_length(utm_source) <= 100),
    ADD COLUMN utm_medium   text CHECK (char_length(utm_medium) <= 100),
    ADD COLUMN utm_campaign text CHECK (char_length(utm_campaign) <= 100);

-- +goose Down
ALTER TABLE card_event
    DROP COLUMN utm_campaign,
    DROP COLUMN utm_medium,
    DROP COLUMN utm_source;
