BEGIN;
CREATE TABLE review_ticket_links (
 review_id uuid PRIMARY KEY REFERENCES product_reviews(id),
 ticket_id uuid NOT NULL UNIQUE,
 ticket_code text NOT NULL,
 actor_id uuid NOT NULL,
 review_version bigint NOT NULL,
 command_key varchar(128) NOT NULL,
 existing boolean NOT NULL,
 linked_at timestamptz,
 UNIQUE(actor_id, command_key)
);
CREATE TABLE review_catalog_ratings (
 product_id uuid NOT NULL,
 sku_code varchar(64) NOT NULL,
 version bigint NOT NULL CHECK (version > 0),
 review_count bigint NOT NULL CHECK (review_count >= 0),
 star_sum bigint NOT NULL CHECK (star_sum BETWEEN review_count AND 5 * review_count),
 synced_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (product_id, sku_code)
);
CREATE INDEX review_trend_date ON product_reviews (created_at,sku_code) WHERE visibility='PUBLIC';
CREATE INDEX review_first_reply ON product_review_history (review_id,recorded_at) WHERE action='REPLY';
COMMIT;
