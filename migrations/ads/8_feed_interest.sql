-- +goose Up
CREATE TABLE feed_interest (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    viewer      text NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    query       varchar(200),
    ad_id       integer REFERENCES ad(id) ON DELETE CASCADE,
    category_id integer REFERENCES category(category_id) ON DELETE SET NULL,
    CHECK (num_nonnulls(query, ad_id) = 1)
);

CREATE INDEX feed_interest_viewer_idx
    ON feed_interest (viewer, occurred_at DESC, id DESC);

CREATE INDEX feed_interest_expiry_idx
    ON feed_interest (occurred_at);

CREATE INDEX feed_interest_ad_idx
    ON feed_interest (ad_id) WHERE ad_id IS NOT NULL;

-- +goose Down
DROP TABLE feed_interest;
