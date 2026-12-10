\set ON_ERROR_STOP on
BEGIN;
-- First installation in a dedicated cluster. Existing role names abort the transaction.
CREATE ROLE goget_auth LOGIN CONNECTION LIMIT 10;
CREATE ROLE goget_ads LOGIN CONNECTION LIMIT 10;
CREATE ROLE goget_onlineconf LOGIN CONNECTION LIMIT 10;
CREATE ROLE goget_access_admin LOGIN CONNECTION LIMIT 1;
SELECT format('ALTER ROLE %I SET %s', role_name, setting)
FROM (VALUES ('goget_auth'), ('goget_ads'), ('goget_onlineconf')) r(role_name)
CROSS JOIN (VALUES ('statement_timeout = ''1500ms'''), ('lock_timeout = ''300ms'''),
                   ('idle_in_transaction_session_timeout = ''30s''')) s(setting)
\gexec
COMMIT;
