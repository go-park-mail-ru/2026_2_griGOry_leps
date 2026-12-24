-- Схема сервиса auth: итог legacy-миграций 1-14 для таблиц аккаунтов.
-- Исторические миграции лежат в migrations/legacy и нужны только для переноса данных.

CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE city (
    city_id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    varchar(100) NOT NULL UNIQUE
);

CREATE UNIQUE INDEX uq_city_name_lower ON city (lower(name));

INSERT INTO city (name) VALUES
    ('Москва'),
    ('Санкт-Петербург'),
    ('Балашиха'),
    ('Химки'),
    ('Мытищи'),
    ('Подольск'),
    ('Королёв'),
    ('Люберцы'),
    ('Красногорск'),
    ('Одинцово'),
    ('Казань'),
    ('Нижний Новгород'),
    ('Екатеринбург'),
    ('Новосибирск')
ON CONFLICT DO NOTHING;

CREATE TABLE user_account (
    user_id        integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    first_name     varchar(100) NOT NULL,
    email          varchar(255) NOT NULL UNIQUE,
    phone_number   varchar(20) NOT NULL UNIQUE,
    birthday       date,
    password_hash  varchar(255) NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    type           varchar(20) NOT NULL DEFAULT 'client'
                   CHECK (type IN ('client', 'seller', 'both', 'admin')),
    city_id        integer REFERENCES city(city_id) ON DELETE SET NULL,
    about          varchar(500) NOT NULL DEFAULT '',
    avatar         varchar(100),
    phone_verified boolean NOT NULL DEFAULT false,
    email_verified boolean NOT NULL DEFAULT false,
    pending_email  varchar(255),
    is_moderator   boolean NOT NULL DEFAULT false
);

CREATE TRIGGER trg_user_account_updated_at
BEFORE UPDATE ON user_account
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE session (
    id text PRIMARY KEY,
    user_id integer NOT NULL REFERENCES user_account(user_id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX idx_session_user_id ON session (user_id);

CREATE TABLE password_reset (
    token_hash char(64) PRIMARY KEY,
    user_id    integer NOT NULL REFERENCES user_account(user_id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

CREATE INDEX idx_password_reset_user_id ON password_reset (user_id, created_at);

CREATE TABLE email_verification (
    token_hash char(64) PRIMARY KEY,
    user_id    integer NOT NULL REFERENCES user_account(user_id) ON DELETE CASCADE,
    email      varchar(255) NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

CREATE INDEX idx_email_verification_user_id ON email_verification (user_id, created_at);


-- OnlineConf: итог legacy-миграций 15-19. Сервис onlineconf работает с базой auth: права администраторов
-- ссылаются на пользователей.
CREATE FUNCTION onlineconf_valid_user_ids(ids jsonb) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE WHEN jsonb_typeof(ids) = 'array' THEN NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(ids) AS elements(id)
        WHERE CASE WHEN jsonb_typeof(id) = 'number' THEN
            id::numeric NOT BETWEEN 1 AND 2147483647 OR trunc(id::numeric) <> id::numeric
        ELSE true END
    ) ELSE false END
$$;

CREATE TABLE onlineconf_entries (
    id      integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    scope   varchar(20) NOT NULL
            CHECK (scope IN ('frontend', 'auth', 'ads', 'search')),
    name    varchar(255) NOT NULL CHECK (name ~ '[^[:space:]]'),
    kind    TEXT NOT NULL CHECK (kind IN ('config', 'flag')),
    value   jsonb NOT NULL,
    UNIQUE (scope, name),
    CONSTRAINT onlineconf_flag_value_check CHECK (
        kind <> 'flag' OR jsonb_typeof(value) = 'boolean' OR (
            jsonb_typeof(value) = 'object'
            AND value ?& ARRAY['rollout_percent', 'included_user_ids', 'excluded_user_ids']
            AND value - ARRAY['rollout_percent', 'included_user_ids', 'excluded_user_ids'] = '{}'::jsonb
            AND CASE WHEN jsonb_typeof(value->'rollout_percent') = 'number' THEN
                (value->>'rollout_percent')::numeric BETWEEN 0 AND 100
                AND trunc((value->>'rollout_percent')::numeric) = (value->>'rollout_percent')::numeric
            ELSE false END
            AND onlineconf_valid_user_ids(value->'included_user_ids')
            AND onlineconf_valid_user_ids(value->'excluded_user_ids')
        )
    ),
    CONSTRAINT onlineconf_search_length_check CHECK (
        scope <> 'search' OR name <> 'max_query_length' OR (
            kind = 'config' AND jsonb_typeof(value) = 'number'
            AND value::text ~ '^[1-9][0-9]*$'
            AND value <= '9223372036854775807'::jsonb
        )
    ),
    CONSTRAINT onlineconf_rollout_integers_check CHECK (
        kind <> 'flag' OR jsonb_typeof(value) <> 'object' OR (
            (value->>'rollout_percent') ~ '^[0-9]+$'
            AND (value->>'included_user_ids') !~ '[.]'
            AND (value->>'excluded_user_ids') !~ '[.]'
        )
    )
);

-- FK не даёт выдать право несуществующему id: его получил бы следующий зарегистрированный.
CREATE TABLE onlineconf_admin (
    user_id    integer PRIMARY KEY REFERENCES user_account(user_id) ON DELETE CASCADE,
    granted_by integer REFERENCES user_account(user_id) ON DELETE SET NULL,
    granted_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE onlineconf_entry_history (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id    integer NOT NULL,
    actor_id    integer NOT NULL REFERENCES user_account(user_id),
    operation   text NOT NULL,
    changed_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
    before_data jsonb,
    after_data  jsonb,

    CONSTRAINT onlineconf_entry_history_operation_check CHECK (operation IN ('create', 'update', 'delete')),
    CONSTRAINT onlineconf_entry_history_data_check CHECK (
        (operation = 'create' AND before_data IS NULL AND after_data IS NOT NULL) OR
        (operation = 'update' AND before_data IS NOT NULL AND after_data IS NOT NULL) OR
        (operation = 'delete' AND before_data IS NOT NULL AND after_data IS NULL)
    )
);

CREATE INDEX onlineconf_entry_history_entry_id_id_idx
    ON onlineconf_entry_history (entry_id, id DESC);

-- Блокируем новые ошибки без изменения существующих записей OnlineConf.
ALTER TABLE onlineconf_entries
    ADD CONSTRAINT onlineconf_search_entry_types_check CHECK (
        scope <> 'search' OR CASE name
            WHEN 'price_sort' THEN kind = 'flag'
            WHEN 'search_button_color' THEN kind = 'config' AND value IN ('"blue"'::jsonb, '"orange"'::jsonb)
            ELSE TRUE
        END
    ) NOT VALID;
