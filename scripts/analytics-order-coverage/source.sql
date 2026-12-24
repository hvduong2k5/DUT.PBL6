-- Read an internally consistent census, without customer or payment details.
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='15s';
WITH streams AS (
 SELECT s.id,s.last_sequence,s.published_sequence,s.publish_state,s.aggregate_id,
 count(e.event_id) n, count(distinct e.stream_sequence) sequences,
 min(e.stream_sequence) lo, max(e.stream_sequence) hi,
 bool_and(e.publish_status='PUBLISHED' AND e.published_at IS NOT NULL AND e.order_id=s.aggregate_id) delivered
 FROM event_streams s LEFT JOIN outbox_events e ON e.stream_id=s.id
 WHERE s.topic='order.events.v3' GROUP BY s.id
), milestones AS (
 SELECT e.event_id,e.order_id,e.aggregate_version,e.ordinal,e.occurred_at,e.event_type
 FROM outbox_events e JOIN streams s ON s.id=e.stream_id
 WHERE e.event_type IN ('vn.omama.order.paid.v3','vn.omama.order.completed.v3')
), expected AS (
 SELECT id FROM orders WHERE cohort='order-core-1'
), placed AS (
 SELECT order_id FROM outbox_events WHERE event_type='vn.omama.order.placed.v3'
)
SELECT json_build_object(
 'asof',transaction_timestamp(),
 'firstSchema',(SELECT min(applied_at) FROM order_migrations),
 'orders',(SELECT count(*) FROM expected),
 'records',(SELECT sum(n) FROM streams),
 'published',(SELECT bool_and(last_sequence=published_sequence AND last_sequence=n AND sequences=n AND lo=1 AND hi=n AND delivered) FROM streams),
 'complete', NOT EXISTS((SELECT * FROM expected EXCEPT ALL SELECT * FROM placed)
 UNION ALL (SELECT * FROM placed EXCEPT ALL SELECT * FROM expected)
 UNION ALL (SELECT aggregate_id FROM streams EXCEPT ALL SELECT * FROM expected)
 UNION ALL (SELECT * FROM expected EXCEPT ALL SELECT aggregate_id FROM streams)),
 'events',(SELECT json_agg(m ORDER BY m.event_id) FROM milestones m)
);
COMMIT;
