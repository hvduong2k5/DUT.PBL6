-- AlterTable: support Idempotency-Key on upload-session creation.
-- Nullable unique index: unlimited NULLs allowed, client keys are unique.
ALTER TABLE "upload_sessions" ADD COLUMN "idempotency_key" VARCHAR(128);

CREATE UNIQUE INDEX "upload_sessions_idempotency_key_key"
  ON "upload_sessions"("idempotency_key");
