BEGIN;
LOCK TABLE product_reviews, product_review_history, product_rating_totals IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT FROM product_reviews) OR EXISTS (SELECT FROM product_rating_totals) THEN
        RAISE EXCEPTION 'Review history or published rating totals must be retained';
    END IF;
END $$;
DROP TABLE product_rating_totals, product_review_history, product_reviews;
COMMIT;
