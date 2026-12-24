-- +goose Up
ALTER TABLE ad
    ADD COLUMN latitude double precision,
    ADD COLUMN longitude double precision,
    ADD CONSTRAINT ad_public_location CHECK (
        (latitude IS NULL AND longitude IS NULL)
        OR (latitude IS NOT NULL AND longitude IS NOT NULL
            AND latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180)
    );

-- +goose Down
ALTER TABLE ad
    DROP CONSTRAINT ad_public_location,
    DROP COLUMN longitude,
    DROP COLUMN latitude;
