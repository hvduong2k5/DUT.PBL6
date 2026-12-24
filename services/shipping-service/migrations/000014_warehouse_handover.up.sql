CREATE TABLE internal_delivery_handovers (
    shipment_id UUID PRIMARY KEY REFERENCES shipments(id),
    assignment_version BIGINT NOT NULL,
    revision BIGINT NOT NULL CHECK (revision > 0),
    actor_id UUID NOT NULL,
    event_id UUID NOT NULL UNIQUE,
    occurred_at TIMESTAMPTZ NOT NULL,
    idempotency_key TEXT NOT NULL CHECK (char_length(idempotency_key) BETWEEN 16 AND 128),
    request_hash TEXT NOT NULL CHECK (request_hash ~ '^[0-9a-f]{64}$'),
    UNIQUE (actor_id, idempotency_key),
    FOREIGN KEY (shipment_id, assignment_version) REFERENCES internal_delivery_acceptances(shipment_id, assignment_version)
);
