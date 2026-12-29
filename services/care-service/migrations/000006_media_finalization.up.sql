BEGIN;

-- Candidate identity is committed before any storage side effect. Abandoned rows
-- remain deletion tombstones: a delayed provider write must not resurrect an orphan.
CREATE TABLE media_finalizations (
    object_key TEXT PRIMARY KEY CHECK (object_key ~ '^care/verified-candidates/[0-9a-f-]{36}$'),
    media_id UUID NOT NULL REFERENCES media_files(id),
    source_key TEXT NOT NULL CHECK (source_key NOT LIKE 'care/verified-candidates/%'),
    state TEXT NOT NULL DEFAULT 'PENDING' CHECK (state IN ('PENDING', 'PUBLISHED', 'ABANDONED')),
    publish_before TIMESTAMPTZ NOT NULL,
    source_delete_after TIMESTAMPTZ NOT NULL,
    source_cleaned BOOLEAN NOT NULL DEFAULT FALSE,
    next_cleanup_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX media_finalization_published ON media_finalizations(media_id) WHERE state = 'PUBLISHED';
CREATE INDEX media_finalization_cleanup ON media_finalizations(next_cleanup_at);

COMMIT;
