ALTER TABLE campaign_executions
    ADD COLUMN dispatch_mode TEXT NOT NULL DEFAULT 'MANUAL'
        CHECK (dispatch_mode IN ('MANUAL', 'SIMULATED'));

CREATE INDEX campaign_simulated_dispatch_due
    ON campaign_executions (starts_at, id)
    WHERE dispatch_mode = 'SIMULATED' AND state = 'SCHEDULED';

CREATE TABLE simulated_campaign_deliveries (
    execution_id UUID PRIMARY KEY REFERENCES campaign_executions(id),
    dispatched_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
