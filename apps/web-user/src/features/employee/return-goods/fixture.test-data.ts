import type { GoodsContext, GoodsReceipt } from "./model";
export const requestID = "66666666-6666-4666-8666-666666666666";
export const ownerID = "77777777-7777-4777-8777-777777777777";
export const lineID = "55555555-5555-4555-8555-555555555555";
export const contextFixture: GoodsContext = {
  contract_version: "inventory-return-goods-context.v1", warehouse_id: "88888888-8888-4888-8888-888888888888",
  registration: { contract_version: "inventory-return-inspection-receipt.v1", request_id: requestID, case_id: "11111111-1111-4111-8111-111111111111", decision_id: "22222222-2222-4222-8222-222222222222", decision_version: 1, order_id: "33333333-3333-4333-8333-333333333333", reverse_shipment_id: "44444444-4444-4444-8444-444444444444", scope_hash: "a".repeat(64), status: "REQUESTED", revision: 1, created_at: "2026-01-01T00:00:00Z" },
  approved_lines: [{ case_line_id: lineID, order_line_id: "line-1", sku: "OCOP-TEST", approved_quantity: 2 }], receipt: null,
};
export const receiptFixture: GoodsReceipt = {
  ...contextFixture.registration, contract_version: "inventory-return-goods-receipt.v1", receipt_id: "99999999-9999-4999-8999-999999999999", warehouse_id: contextFixture.warehouse_id,
  received_by: ownerID, status: "RECEIVED_PENDING_INSPECTION", revision: 1, lines: [{ case_line_id: lineID, received_quantity: 1 }], received_at: "2026-01-01T01:00:00Z",
} as GoodsReceipt;
// Build a closed receipt: registration-only created_at is intentionally excluded.
delete (receiptFixture as unknown as Record<string, unknown>).created_at;
