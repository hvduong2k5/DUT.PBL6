BEGIN;
CREATE TABLE product_reviews (
    id uuid PRIMARY KEY,
    principal_id uuid NOT NULL,
    order_id uuid NOT NULL,
    order_line_id uuid NOT NULL,
    product_id uuid NOT NULL,
    sku_code varchar(64) NOT NULL CHECK (sku_code ~ '^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$'),
    rating smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment text NOT NULL CHECK (char_length(comment) <= 1000),
    visibility text NOT NULL DEFAULT 'PUBLIC' CHECK (visibility IN ('PUBLIC','HIDDEN')),
    seller_reply text NOT NULL DEFAULT '' CHECK (char_length(seller_reply) <= 1000),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (principal_id, order_id, order_line_id)
);
CREATE INDEX product_reviews_visible ON product_reviews (product_id, created_at DESC, id DESC)
    WHERE visibility = 'PUBLIC';
CREATE INDEX product_reviews_variant_visible ON product_reviews (product_id, sku_code, created_at DESC, id DESC)
    WHERE visibility = 'PUBLIC';

-- One revision also serves as the durable receipt for each accepted write.
CREATE TABLE product_review_history (
    review_id uuid NOT NULL REFERENCES product_reviews(id),
    version bigint NOT NULL CHECK (version > 0),
    actor_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('CREATE','EDIT','REPLY','HIDE','RESTORE')),
    reason text NOT NULL DEFAULT '',
    rating smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment text NOT NULL,
    seller_reply text NOT NULL,
    visibility text NOT NULL CHECK (visibility IN ('PUBLIC','HIDDEN')),
    idempotency_key varchar(128) NOT NULL CHECK (length(idempotency_key) >= 16),
    request_hash text NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id, version),
    UNIQUE (actor_id, idempotency_key),
    CHECK (action NOT IN ('HIDE','RESTORE') OR btrim(reason) <> '')
);

-- Serialize product rollups across different buyers and SKUs.
CREATE TABLE product_rating_totals (
    product_id uuid NOT NULL,
    sku_code varchar(64) NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    review_count bigint NOT NULL CHECK (review_count >= 0),
    star_sum bigint NOT NULL CHECK (star_sum BETWEEN review_count AND 5 * review_count),
    PRIMARY KEY (product_id, sku_code)
);
COMMIT;
