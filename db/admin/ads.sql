\set ON_ERROR_STOP on
BEGIN;
REVOKE ALL ON DATABASE :"DBNAME" FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE :"DBNAME" TO goget_ads;
GRANT USAGE ON SCHEMA public TO goget_ads;
GRANT SELECT ON category, review, review_image TO goget_ads;
GRANT SELECT, INSERT, UPDATE, DELETE ON ad, ad_image, address TO goget_ads;
GRANT SELECT, INSERT, UPDATE (user_id) ON cart TO goget_ads;
GRANT SELECT, INSERT, UPDATE ON orders TO goget_ads;
GRANT SELECT, INSERT, DELETE ON cart_item, favorites TO goget_ads;
GRANT SELECT, INSERT ON order_item, order_seller, views TO goget_ads;
GRANT SELECT, INSERT, UPDATE (listing_title) ON conversation TO goget_ads;
GRANT SELECT, INSERT, UPDATE (status) ON message TO goget_ads;
-- Migration 3 introduces auto-replies. Setup reapplies grants after migrations.
SELECT to_regclass('public.seller_auto_reply') IS NOT NULL AS has_auto_reply \gset
\if :has_auto_reply
GRANT SELECT, INSERT, UPDATE ON public.seller_auto_reply TO goget_ads;
\endif
GRANT INSERT ON moderation_decision, ad_status_event, price_history, seller_report TO goget_ads;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
COMMIT;
