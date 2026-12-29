BEGIN;
-- Opt-in demo inventory. A provisioned row represents exactly one separate
-- unit allocated to one inspected case. No access to sellable Inventory.
CREATE TABLE qa_replacement_units (
    case_id uuid PRIMARY KEY REFERENCES return_cases(id),
    decision_id uuid NOT NULL UNIQUE REFERENCES return_decisions(id),
    warehouse_id uuid NOT NULL,
    sku text NOT NULL CHECK (length(trim(sku)) BETWEEN 1 AND 150),
    available smallint NOT NULL DEFAULT 1 CHECK (available IN (0,1))
);
CREATE TABLE qa_replacement_events (
    case_id uuid NOT NULL REFERENCES qa_replacement_units(case_id),
    action text NOT NULL CHECK (action IN ('PACK','DISPATCH','CONFIRM')),
    actor_id uuid NOT NULL,
    command_key uuid NOT NULL UNIQUE,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (case_id,action)
);
COMMIT;
