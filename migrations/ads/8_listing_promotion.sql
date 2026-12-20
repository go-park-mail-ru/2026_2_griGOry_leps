-- +goose Up
CREATE TABLE listing_promotion (
    payment_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ad_id integer NOT NULL REFERENCES ad(id) ON DELETE CASCADE,
    price_kopecks integer NOT NULL CHECK (price_kopecks > 0),
    duration_hours integer NOT NULL CHECK (duration_hours > 0),
    paid_at timestamptz,
    expires_at timestamptz,
    cancelled_at timestamptz,
    CHECK ((paid_at IS NULL) = (expires_at IS NULL)),
    CHECK (expires_at > paid_at)
);

CREATE UNIQUE INDEX listing_promotion_pending ON listing_promotion(ad_id)
    WHERE paid_at IS NULL AND cancelled_at IS NULL;
CREATE INDEX listing_promotion_ad ON listing_promotion(ad_id, expires_at);
CREATE INDEX listing_promotion_expiry ON listing_promotion(expires_at) WHERE paid_at IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION cancel_listing_promotion() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE listing_promotion SET cancelled_at = clock_timestamp()
    WHERE ad_id = NEW.id AND cancelled_at IS NULL
      AND (paid_at IS NULL OR expires_at > statement_timestamp());
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER cancel_listing_promotion_on_close
AFTER UPDATE OF status ON ad FOR EACH ROW
WHEN (NEW.status IN ('closed', 'sold') AND NEW.status IS DISTINCT FROM OLD.status)
EXECUTE FUNCTION cancel_listing_promotion();

-- +goose Down
DROP TRIGGER cancel_listing_promotion_on_close ON ad;
DROP FUNCTION cancel_listing_promotion();
DROP TABLE listing_promotion;
