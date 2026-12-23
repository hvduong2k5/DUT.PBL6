BEGIN;
CREATE TABLE product_review_photos (
 id uuid PRIMARY KEY, owner_id uuid NOT NULL, upload_key varchar(128) NOT NULL,
 size_bytes integer NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
 mime text NOT NULL CHECK(mime IN ('image/jpeg','image/png','image/webp')),
 sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL DEFAULT now()+interval '1 hour',
 status text NOT NULL DEFAULT 'UPLOADING' CHECK(status IN ('UPLOADING','CLEAN','PENDING','APPROVED','REJECTED')),
 preview bytea, review_id uuid REFERENCES product_reviews(id),
 moderator_id uuid,reason text,decision_key text,decision_hash text,decided_at timestamptz,
 UNIQUE(owner_id,upload_key), UNIQUE(moderator_id,decision_key),
 CHECK((review_id IS NULL)=(status IN ('UPLOADING','CLEAN'))),
 CHECK((moderator_id IS NOT NULL)=(status IN ('APPROVED','REJECTED')))
);
CREATE INDEX review_photos_review ON product_review_photos(review_id,status);
COMMIT;
