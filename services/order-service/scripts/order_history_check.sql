-- Read-only incident triage for Order 1..22. Use one explicit Order schema.
-- Empty arrays mean only that these markers match, never permission to repair.
WITH relations AS (
    SELECT oid, relname FROM pg_catalog.pg_class
    WHERE relnamespace = current_schema()::regnamespace AND relkind = 'r'
), required_tables(name) AS (
    VALUES ('order_voucher_finalizations'), ('core_care_return_holds'),
           ('core_care_return_admissions'), ('core_care_return_cancellations'),
           ('care_refund_requests'), ('core_cod_settlements'), ('order_loyalty_deliveries')
), required_columns(tbl, col, typ) AS (
    VALUES ('checkout_operations','campaign_id','uuid'),
           ('payment_refund_approvals','care_request_id','uuid'),
           ('core_cod_settlements','recorded_by','uuid'),
           ('core_cod_settlements','reference','text'),
           ('core_cod_settlements','expected_version','bigint')
), required_triggers(tbl, name, fn) AS (
    VALUES ('care_refund_requests','protect_care_refund_request_row','protect_care_refund_request'),
           ('care_refund_requests','protect_care_refund_request_truncate','protect_care_refund_request'),
           ('core_cod_settlements','cod_statement_immutable','immutable_audit'),
           ('order_milestones','completed_order_loyalty','enqueue_order_loyalty')
), required_indexes(tbl, name, is_unique) AS (
    VALUES ('care_refund_requests','care_refund_requests_order',false),
           ('payment_refund_approvals','payment_refund_approvals_live_care_request',true),
           ('order_loyalty_deliveries','pending_order_loyalty',false)
), missing(marker) AS (
    SELECT name FROM required_tables t WHERE NOT EXISTS (
        SELECT FROM relations r WHERE r.relname=t.name)
    UNION ALL
    SELECT tbl || '.' || col FROM required_columns c WHERE NOT EXISTS (
        SELECT FROM relations r JOIN pg_catalog.pg_attribute a ON a.attrelid=r.oid
        WHERE r.relname=c.tbl AND a.attname=c.col AND NOT a.attisdropped AND a.atttypid=c.typ::regtype)
    UNION ALL
    SELECT name FROM required_triggers t WHERE NOT EXISTS (
        SELECT FROM relations r JOIN pg_catalog.pg_trigger g ON g.tgrelid=r.oid
        JOIN pg_catalog.pg_proc p ON p.oid=g.tgfoid
        WHERE r.relname=t.tbl AND g.tgname=t.name AND g.tgenabled IN ('O','A')
          AND p.proname=t.fn AND p.pronamespace=current_schema()::regnamespace)
    UNION ALL
    SELECT name FROM required_indexes i WHERE NOT EXISTS (
        SELECT FROM relations r JOIN pg_catalog.pg_index x ON x.indrelid=r.oid
        JOIN pg_catalog.pg_class k ON k.oid=x.indexrelid
        WHERE r.relname=i.tbl AND k.relname=i.name AND x.indisvalid AND x.indisready
          AND x.indisunique=i.is_unique)
    UNION ALL
    SELECT 'care_request_fk' WHERE NOT EXISTS (
        SELECT FROM pg_catalog.pg_constraint c JOIN relations a ON a.oid=c.conrelid
        JOIN relations b ON b.oid=c.confrelid
        JOIN pg_catalog.pg_attribute f ON f.attrelid=a.oid AND c.conkey=ARRAY[f.attnum]
        WHERE a.relname='payment_refund_approvals' AND b.relname='care_refund_requests'
          AND f.attname='care_request_id' AND c.contype='f' AND c.convalidated)
)
SELECT ARRAY(SELECT generate_series(1,22) EXCEPT SELECT version FROM order_migrations ORDER BY 1) AS missing_versions,
       ARRAY(SELECT version FROM order_migrations GROUP BY version
             HAVING version NOT BETWEEN 1 AND 22 OR count(*)<>1 ORDER BY version) AS unexpected_versions,
       ARRAY(SELECT marker FROM missing ORDER BY marker) AS missing_or_invalid_markers;
