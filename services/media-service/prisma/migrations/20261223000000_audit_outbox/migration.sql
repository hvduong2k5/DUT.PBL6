-- Transactional outbox for the shared AuditRecordEvent
-- (vn.omama.audit.record.v1) produced by Media on sensitive operations.
CREATE TABLE "audit_outbox" (
    "id" UUID NOT NULL DEFAULT gen_random_uuid(),
    "aggregate_type" VARCHAR(64) NOT NULL,
    "aggregate_id" VARCHAR(128) NOT NULL,
    "event_type" VARCHAR(128) NOT NULL,
    "topic" VARCHAR(128) NOT NULL,
    "payload" JSONB NOT NULL,
    "status" VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    "attempts" INTEGER NOT NULL DEFAULT 0,
    "last_error" TEXT NOT NULL DEFAULT '',
    "created_at" TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "published_at" TIMESTAMPTZ(6),

    CONSTRAINT "audit_outbox_pkey" PRIMARY KEY ("id")
);

CREATE INDEX "idx_audit_outbox_pending" ON "audit_outbox"("status", "created_at");
CREATE INDEX "idx_audit_outbox_aggregate" ON "audit_outbox"("aggregate_type", "aggregate_id");
