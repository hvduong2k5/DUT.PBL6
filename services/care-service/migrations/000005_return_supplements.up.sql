BEGIN;

CREATE TABLE return_supplements (
    id UUID PRIMARY KEY,
    return_case_id UUID NOT NULL REFERENCES return_cases(id),
    submitted_by UUID NOT NULL,
    message TEXT NOT NULL CHECK (char_length(message) <= 2000),
    file_ids UUID[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL,
    CHECK (cardinality(file_ids) <= 6),
    CHECK (char_length(btrim(message)) > 0 OR cardinality(file_ids) > 0)
);

CREATE INDEX idx_return_supplements_case ON return_supplements(return_case_id, created_at, id);

COMMIT;
