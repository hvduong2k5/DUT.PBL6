-- Separate mutable transport journal; immutable examination/event evidence is unchanged.
CREATE TABLE inventory_return_event_deliveries (
    event_id uuid PRIMARY KEY REFERENCES inventory_return_inspection_outbox(event_id),
    topic varchar(100) NOT NULL DEFAULT 'inventory.return-examinations.v1'
        CHECK (topic = 'inventory.return-examinations.v1'),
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
CREATE INDEX inventory_return_event_delivery_pending ON inventory_return_event_deliveries(next_attempt_at,event_id) WHERE status='PENDING';
-- Retained events from previous binaries become pending, never implicitly sent.
INSERT INTO inventory_return_event_deliveries(event_id) SELECT event_id FROM inventory_return_inspection_outbox;
