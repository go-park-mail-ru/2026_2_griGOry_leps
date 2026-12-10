\set ON_ERROR_STOP on
BEGIN;
REVOKE ALL ON DATABASE :"DBNAME" FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE :"DBNAME" TO goget_auth, goget_onlineconf, goget_access_admin;
GRANT USAGE ON SCHEMA public TO goget_auth, goget_onlineconf, goget_access_admin;
GRANT SELECT, INSERT (email, password_hash, first_name, phone_number),
      UPDATE (first_name, phone_verified, phone_number, email_verified, email, city_id,
              about, pending_email, password_hash, avatar) ON user_account TO goget_auth;
GRANT SELECT, INSERT (name), UPDATE (name) ON city TO goget_auth;
GRANT SELECT, INSERT, UPDATE (used_at) ON password_reset, email_verification TO goget_auth;
GRANT SELECT, INSERT, DELETE ON session TO goget_auth;
GRANT SELECT, INSERT, UPDATE (scope, name, value), DELETE ON onlineconf_entries TO goget_onlineconf;
GRANT SELECT, INSERT ON onlineconf_entry_history TO goget_onlineconf;
GRANT SELECT ON onlineconf_admin TO goget_onlineconf;
GRANT INSERT (user_id, granted_by), SELECT (user_id) ON onlineconf_admin TO goget_access_admin;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
COMMIT;
