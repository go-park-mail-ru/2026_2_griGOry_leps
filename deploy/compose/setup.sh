#!/bin/sh
set -eu
cd /opt/goget
export PGUSER=postgres PGHOST=/var/run/postgresql

# roles.sql is atomic. The cluster belongs exclusively to this Compose project.
if [ "$(psql -XAt -d postgres -c "select count(*) from pg_roles where rolname='goget_auth'")" = 0 ]; then
    psql -X -d postgres -f admin/roles.sql
fi
psql -X -v ON_ERROR_STOP=1 -d postgres <<'SQL'
\getenv auth HW3_AUTH_PASSWORD
\getenv admin HW3_DB_PASSWORD
\getenv ads HW3_ADS_PASSWORD
\getenv conf HW3_CONF_PASSWORD
\getenv operator HW3_OPERATOR_PASSWORD
ALTER ROLE goget_auth PASSWORD :'auth';
ALTER ROLE postgres PASSWORD :'admin';
ALTER ROLE goget_ads PASSWORD :'ads';
ALTER ROLE goget_onlineconf PASSWORD :'conf';
ALTER ROLE goget_access_admin PASSWORD :'operator';
SELECT format('CREATE DATABASE %I', name)
FROM (VALUES ('goget_auth'), ('goget_ads')) AS db(name)
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = name)
\gexec
SQL
for service in auth ads; do
    db="goget_$service"
    goose -dir "migrations/$service" -table "goose_$service" postgres "host=$PGHOST user=postgres dbname=$db sslmode=disable" up
    psql -X -d "$db" -f "admin/$service.sql"
    # Apply the existing demo seed and its marker in one transaction.
    if [ "$(psql -XAt -d "$db" -c "select to_regclass('public.hw3_demo_seed') is null")" = t ]; then
        sed -e 's/\r$//' -e '/^COMMIT;$/i CREATE TABLE public.hw3_demo_seed (applied_at timestamptz DEFAULT now());' \
            "seed_$service.sql" | psql -X -v ON_ERROR_STOP=1 -d "$db"
    fi
done
