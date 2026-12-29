-- Demo audit ledger: 12 realistic events for four entities.
-- Run after migrations 001/002/003 as the migration/owner role:
--   psql -v ON_ERROR_STOP=1 -d audit_db -f demo/seed-demo.sql
-- Every event goes through audit.append_event(jsonb), so the per-entity hash
-- chains are valid and audit.integrity returns ok for each demo entity.
-- The fixed event ids and the owner-only cleanup make the seed re-runnable.

\set ON_ERROR_STOP on

ALTER TABLE audit.audit_entries DISABLE TRIGGER audit_entries_append_only;
DELETE FROM audit.audit_entries
 WHERE entity_id IN ('ORDER-DEMO-1001', 'SKU-DEMO-001', 'RET-DEMO-7', 'PAY-DEMO-9');
ALTER TABLE audit.audit_entries ENABLE TRIGGER audit_entries_append_only;
DELETE FROM audit.hash_chain_segments
 WHERE entity_id IN ('ORDER-DEMO-1001', 'SKU-DEMO-001', 'RET-DEMO-7', 'PAY-DEMO-9');

CREATE OR REPLACE FUNCTION pg_temp.demo_evt(
  p_id text, p_entity_type text, p_entity_id text, p_seq bigint,
  p_prev text, p_curr text, p_actor text, p_role text, p_action text,
  p_outcome text, p_before jsonb, p_after jsonb, p_reason text,
  p_request text, p_time timestamptz
) RETURNS jsonb LANGUAGE sql AS $$
  SELECT jsonb_build_object(
    'specversion', '1.0',
    'id', p_id,
    'source', 'https://omama.vn/services/demo-service',
    'type', 'vn.omama.audit.record.v1',
    'subject', 'entity:' || lower(p_entity_type) || ':' || p_entity_id,
    'time', to_char(p_time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
    'datacontenttype', 'application/json',
    'traceparent', '00-0123456789abcdef0123456789abcdef-0123456789abcdef-01',
    'data', jsonb_build_object(
      'actor_id', p_actor,
      'actor_role', p_role,
      'ip_address', '203.0.113.10',
      'action', p_action,
      'entity_type', p_entity_type,
      'entity_id', p_entity_id,
      'before_state', p_before,
      'after_state', p_after,
      'change_reason', p_reason,
      'outcome', p_outcome,
      'sequence', p_seq,
      'requestId', p_request,
      'prev_entity_hash', p_prev,
      'current_entity_hash', p_curr
    )
  );
$$;

-- FULFILLMENT_ORDER / ORDER-DEMO-1001: create, assign, denied packing, failed shipping.
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000001', 'FULFILLMENT_ORDER', 'ORDER-DEMO-1001', 1,
  repeat('0', 64), repeat('11', 32), 'staff:7d4c2f02-6a51-4a1f-9d54-2f2b7a0f9f10', 'SALES', 'CreateOrder',
  'SUCCESS', '{}', '{"status": "CREATED", "total": 1250000}', 'Tạo đơn hàng demo', 'req-demo-0001', '2026-12-18T08:00:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000002', 'FULFILLMENT_ORDER', 'ORDER-DEMO-1001', 2,
  repeat('11', 32), repeat('12', 32), 'staff:7d4c2f02-6a51-4a1f-9d54-2f2b7a0f9f10', 'SALES', 'AssignTask',
  'SUCCESS', '{"status": "CREATED"}', '{"status": "ASSIGNED", "assignee": "PACKER-2"}', 'Phân công đóng gói', 'req-demo-0002', '2026-12-18T08:05:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000003', 'FULFILLMENT_ORDER', 'ORDER-DEMO-1001', 3,
  repeat('12', 32), repeat('13', 32), 'staff:9a1b7c3d-1f2e-4a5b-8c6d-0e1f2a3b4c5d', 'WAREHOUSE', 'PackAttempt',
  'DENIED', '{"status": "ASSIGNED"}', '{"status": "ASSIGNED", "reason": "Thiếu kiện đóng gói"}', 'Từ chối đóng gói do thiếu chứng từ', 'req-demo-0003', '2026-12-18T08:20:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000004', 'FULFILLMENT_ORDER', 'ORDER-DEMO-1001', 4,
  repeat('13', 32), repeat('14', 32), 'staff:9a1b7c3d-1f2e-4a5b-8c6d-0e1f2a3b4c5d', 'WAREHOUSE', 'ShipOrder',
  'FAILED', '{"status": "ASSIGNED"}', '{"status": "ASSIGNED", "carrierError": "TIMEOUT"}', 'Nhà vận chuyển không phản hồi', 'req-demo-0004', '2026-12-18T09:00:00Z'));

-- PRODUCT / SKU-DEMO-001: create, price update, pause.
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000005', 'PRODUCT', 'SKU-DEMO-001', 1,
  repeat('0', 64), repeat('21', 32), 'staff:aa10bb20-cc30-4d40-8e50-ff60aa70bb80', 'CATALOG', 'CreateSku',
  'SUCCESS', '{}', '{"skuCode": "SKU-DEMO-001", "price": 250000, "saleStatus": "ON_SALE"}', 'Tạo SKU demo', 'req-demo-0005', '2026-12-17T10:00:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000006', 'PRODUCT', 'SKU-DEMO-001', 2,
  repeat('21', 32), repeat('22', 32), 'staff:aa10bb20-cc30-4d40-8e50-ff60aa70bb80', 'CATALOG', 'UpdatePrice',
  'SUCCESS', '{"price": 250000}', '{"price": 275000}', 'Điều chỉnh giá demo', 'req-demo-0006', '2026-12-19T02:30:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000007', 'PRODUCT', 'SKU-DEMO-001', 3,
  repeat('22', 32), repeat('23', 32), 'staff:bb20cc30-dd40-4e50-8f60-aa70bb80cc90', 'CATALOG', 'PauseSku',
  'SUCCESS', '{"saleStatus": "ON_SALE"}', '{"saleStatus": "PAUSED"}', 'Tạm dừng bán demo', 'req-demo-0007', '2026-12-19T03:00:00Z'));

-- RETURN_CASE / RET-DEMO-7: customer request, care approval, warehouse receipt.
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000008', 'RETURN_CASE', 'RET-DEMO-7', 1,
  repeat('0', 64), repeat('31', 32), 'customer:5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b', 'CUSTOMER', 'CreateReturn',
  'SUCCESS', '{}', '{"status": "REQUESTED", "reason": "Sản phẩm lỗi"}', 'Khách gửi yêu cầu đổi trả', 'req-demo-0008', '2026-12-16T14:00:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000009', 'RETURN_CASE', 'RET-DEMO-7', 2,
  repeat('31', 32), repeat('32', 32), 'staff:cc30dd40-ee50-4f60-8a70-bb80cc90dd00', 'CARE', 'ReviewReturn',
  'SUCCESS', '{"status": "REQUESTED"}', '{"status": "APPROVED"}', 'CSKH duyệt hồ sơ demo', 'req-demo-0009', '2026-12-17T08:00:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000010', 'RETURN_CASE', 'RET-DEMO-7', 3,
  repeat('32', 32), repeat('33', 32), 'staff:dd40ee50-ff60-4a70-8b80-cc90dd00ee10', 'WAREHOUSE', 'ReceiveGoods',
  'SUCCESS', '{"status": "APPROVED"}', '{"status": "RECEIVED", "quantity": 1}', 'Kho nhận hàng trả demo', 'req-demo-0010', '2026-12-18T11:00:00Z'));

-- PAYMENT / PAY-DEMO-9: capture, then a denied refund.
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000011', 'PAYMENT', 'PAY-DEMO-9', 1,
  repeat('0', 64), repeat('41', 32), 'staff:ee50ff60-aa70-4b80-8c90-dd00ee10ff20', 'FINANCE', 'CapturePayment',
  'SUCCESS', '{}', '{"amount": 1250000, "status": "CAPTURED"}', 'Ghi nhận thanh toán demo', 'req-demo-0011', '2026-12-18T09:10:00Z'));
SELECT audit.append_event(pg_temp.demo_evt(
  'd0000000-0000-4000-8000-000000000012', 'PAYMENT', 'PAY-DEMO-9', 2,
  repeat('41', 32), repeat('42', 32), 'staff:ee50ff60-aa70-4b80-8c90-dd00ee10ff20', 'FINANCE', 'RefundPayment',
  'DENIED', '{"status": "CAPTURED"}', '{"status": "CAPTURED"}', 'Từ chối hoàn tiền do thiếu phê duyệt', 'req-demo-0012', '2026-12-20T06:00:00Z'));

DO $$
DECLARE
  n bigint;
  r jsonb;
BEGIN
  SELECT count(*) INTO n FROM audit.audit_entries
   WHERE entity_id IN ('ORDER-DEMO-1001', 'SKU-DEMO-001', 'RET-DEMO-7', 'PAY-DEMO-9');
  IF n <> 12 THEN RAISE EXCEPTION 'expected 12 demo events, got %', n; END IF;
  FOR r IN
    SELECT audit.integrity(entity_type, entity_id)
    FROM (VALUES
      ('FULFILLMENT_ORDER', 'ORDER-DEMO-1001'),
      ('PRODUCT', 'SKU-DEMO-001'),
      ('RETURN_CASE', 'RET-DEMO-7'),
      ('PAYMENT', 'PAY-DEMO-9')
    ) AS demo(entity_type, entity_id)
  LOOP
    IF r <> '{"ok": true}'::jsonb THEN RAISE EXCEPTION 'demo chain is broken: %', r; END IF;
  END LOOP;
END $$;

\echo 'audit demo seed: PASS (12 events, 4 intact chains)'
