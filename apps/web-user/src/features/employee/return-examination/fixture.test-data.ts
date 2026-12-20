import { contextFixture, receiptFixture, ownerID, lineID } from "../return-goods/fixture.test-data";
import type { Examination, ExaminationContext } from "./model";
export { requestID, ownerID, lineID } from "../return-goods/fixture.test-data";
export const context: ExaminationContext = {
  contract_version: "inventory-return-examination-context.v1", registration: contextFixture.registration,
  warehouse_id: contextFixture.warehouse_id, approved_lines: contextFixture.approved_lines, goods_receipt: receiptFixture, examination: null,
};
export const examination: Examination = {
  contract_version: "inventory-return-examination.v1", inspection_id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", goods_receipt_id: receiptFixture.receipt_id,
  request_id: receiptFixture.request_id, case_id: receiptFixture.case_id, decision_id: receiptFixture.decision_id, decision_version: receiptFixture.decision_version,
  order_id: receiptFixture.order_id, reverse_shipment_id: receiptFixture.reverse_shipment_id, scope_hash: receiptFixture.scope_hash,
  warehouse_id: receiptFixture.warehouse_id, inspected_by: ownerID, status: "RECORDED_PENDING_DISPOSITION", disposition: "QUARANTINE", revision: 1,
  lines: [{ case_line_id: lineID, intact_quantity: 1, damaged_quantity: 0, undetermined_quantity: 0 }], recorded_at: "2026-01-01T02:00:00Z",
};
export const counts = { [lineID]: { intact: "1", damaged: "0", undetermined: "0" } };
