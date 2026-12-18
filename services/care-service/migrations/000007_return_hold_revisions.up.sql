BEGIN;
CREATE TABLE return_hold_revisions (
    case_id UUID NOT NULL REFERENCES return_cases(id),
    revision INTEGER NOT NULL CHECK(revision>0),
    order_id VARCHAR(100) NOT NULL,
    active BOOLEAN NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(case_id,revision)
);
CREATE FUNCTION immutable_return_hold_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Return hold revisions are immutable'; END $$;
CREATE TRIGGER return_hold_revision_immutable BEFORE UPDATE OR DELETE ON return_hold_revisions
FOR EACH ROW EXECUTE FUNCTION immutable_return_hold_revision();
COMMIT;
