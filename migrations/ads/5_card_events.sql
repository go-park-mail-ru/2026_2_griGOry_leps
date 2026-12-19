-- +goose Up
CREATE TABLE card_event (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id  uuid NOT NULL,
    pointer     text NOT NULL CHECK (pointer IN ('mouse', 'touch')),
    type        text NOT NULL CHECK (type IN ('impression', 'hover', 'click')),
    source      text NOT NULL CHECK (source IN ('home', 'category', 'search', 'listing', 'seller', 'favorites')),
    listing_id  integer NOT NULL,
    event_at    timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX card_event_received_at_idx ON card_event (received_at);
CREATE INDEX card_event_listing_idx ON card_event (listing_id, received_at);

-- +goose Down
DROP TABLE card_event;
