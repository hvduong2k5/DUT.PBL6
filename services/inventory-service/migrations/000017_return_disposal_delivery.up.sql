-- Mutable transport journal for disposal results; the immutable result is unchanged.
CREATE TABLE inventory_return_disposal_deliveries (
    event_id uuid PRIMARY KEY REFERENCES inventory_return_disposal_results(event_id),
    topic varchar(100) NOT NULL DEFAULT 'inventory.return-dispositions.v1'
        CHECK (topic = 'inventory.return-dispositions.v1'),
    status varchar(16) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING','PUBLISHED','FAILED')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 8),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_attempt_at timestamptz,
    published_at timestamptz,
    error_code varchar(40) CHECK (error_code IN ('INVALID_EVIDENCE','BROKER_UNAVAILABLE','PUBLISH_PANIC')),
    CHECK ((status = 'PUBLISHED') = (published_at IS NOT NULL)),
    CHECK (status <> 'PENDING' OR attempts < 8),
    CHECK (status <> 'PUBLISHED' OR (attempts > 0 AND error_code IS NULL)),
    CHECK (status <> 'FAILED' OR error_code IS NOT NULL)
);
CREATE INDEX inventory_return_disposal_delivery_pending ON inventory_return_disposal_deliveries(next_attempt_at,event_id) WHERE status='PENDING';
-- Results recorded before this migration (none can exist before delivery shipped) become pending.
INSERT INTO inventory_return_disposal_deliveries(event_id) SELECT event_id FROM inventory_return_disposal_results;
