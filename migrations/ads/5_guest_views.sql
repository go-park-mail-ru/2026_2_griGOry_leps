-- +goose Up
ALTER TABLE views ADD COLUMN visitor_id uuid;

CREATE UNIQUE INDEX idx_first_guest_view ON views (ad_id, visitor_id) WHERE is_first;

-- +goose Down
-- Гостевые просмотры удаляются намеренно: без visitor_id их нельзя отличить от строк без пользователя.
DELETE FROM views WHERE visitor_id IS NOT NULL;
DROP INDEX idx_first_guest_view;
ALTER TABLE views DROP COLUMN visitor_id;
