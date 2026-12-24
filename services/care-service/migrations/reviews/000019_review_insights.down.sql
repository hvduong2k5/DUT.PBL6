BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT FROM review_ticket_links) THEN RAISE EXCEPTION 'Preserve ticket links before downgrade'; END IF;
END $$;
DROP INDEX review_first_reply;
DROP INDEX review_trend_date;
DROP TABLE review_catalog_ratings;
DROP TABLE review_ticket_links;
COMMIT;
