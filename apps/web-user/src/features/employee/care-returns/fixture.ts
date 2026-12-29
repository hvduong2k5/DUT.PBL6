import type { StaffReturnCase } from "./model";
// Synthetic fixture for unit/render tests only; never used as a runtime fallback.
export const returnFixture: StaffReturnCase = {
  case_id: "11111111-1111-4111-8111-111111111111", case_number: "RET-TEST", order_id: "order-test", order_number: "ORD-TEST",
  status: "REVIEWING", revision: 2, customer_note: "Package damaged", reason_code: "DAMAGED", evidence_file_ids: [], supplements: [], decision: null, reverse_shipment_id: "", updated_at: "2026-11-30T00:00:00Z",
  lines: [{case_line_id: "22222222-2222-4222-8222-222222222222", order_line_id: "line-test", product_name: "Mè xửng", sku: "SKU-TEST", purchased_quantity: 3, requested_quantity: 2, refundable_unit_ceiling_minor: 10000, refundable_ceiling_minor: 20000, currency: "VND"}]
};
