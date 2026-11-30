-- +goose Up
-- Блокируем новые ошибки без изменения существующих записей OnlineConf.
ALTER TABLE onlineconf_entries
    ADD CONSTRAINT onlineconf_search_entry_types_check CHECK (
        scope <> 'search' OR CASE name
            WHEN 'price_sort' THEN kind = 'flag'
            WHEN 'search_button_color' THEN kind = 'config' AND value IN ('"blue"'::jsonb, '"orange"'::jsonb)
            ELSE TRUE
        END
    ) NOT VALID;

-- +goose Down
ALTER TABLE onlineconf_entries DROP CONSTRAINT onlineconf_search_entry_types_check;
