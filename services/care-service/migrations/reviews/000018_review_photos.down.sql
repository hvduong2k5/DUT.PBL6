BEGIN;
LOCK TABLE product_review_photos IN ACCESS EXCLUSIVE MODE;
DO $$ BEGIN
 IF EXISTS(SELECT FROM product_review_photos) THEN RAISE EXCEPTION 'Review photo evidence must be retained'; END IF;
END $$;
DROP TABLE product_review_photos;
COMMIT;
