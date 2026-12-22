export const returnStatuses = ["REQUESTED", "NEEDS_INFORMATION", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "REJECTED", "IN_FULFILLMENT", "COMPLETED", "CLOSED"] as const;
export const caseIdPattern = /^(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u;
export interface StaffReturnLine {
  case_line_id: string; order_line_id: string; product_name: string; sku: string;
  purchased_quantity: number; requested_quantity: number;
  refundable_ceiling_minor: number; refundable_unit_ceiling_minor: number; currency: string;
}
export interface StaffReturnCase {
  requested_resolution?: string;
  exchange_status?: string;
  case_id: string; case_number: string; order_id: string; order_number: string; status: string; revision: number;
  customer_note: string; reason_code: string; lines: StaffReturnLine[]; evidence_file_ids: string[] | null;
  supplements: Array<{messageId: string; message: string; fileIds: string[]; occurredAt: string}>;
  decision: null | {outcome: string; reason: string; return_required: boolean; approved_total_minor: number; currency: string};
  reverse_shipment_id: string; updated_at: string;
}
export interface DecisionDraftLine { return_case_line_id: string; approved_quantity: number; approved_amount_minor: number; reason_code: string }
export interface ReturnAction {
  action: "START_REVIEW" | "REQUEST_INFORMATION" | "CLOSE_REJECTED" | "DECIDE"; expected_revision: number; note: string;
  reason_code?: string; return_required?: boolean; lines?: DecisionDraftLine[];
}
function object(value: unknown): value is Record<string, unknown> { return !!value && typeof value === "object" && !Array.isArray(value); }
export function parseAction(value: unknown): ReturnAction | undefined {
  if (!object(value) || Object.keys(value).some(key => !["action", "expected_revision", "note", "reason_code", "return_required", "lines"].includes(key))) return;
  if (!["START_REVIEW", "REQUEST_INFORMATION", "CLOSE_REJECTED", "DECIDE"].includes(String(value.action)) || !Number.isSafeInteger(value.expected_revision) || Number(value.expected_revision) < 1 || Number(value.expected_revision) > 2147483647) return;
  if (typeof value.note !== "string" || !value.note.trim() || new TextEncoder().encode(value.note.trim()).length > 2000 || value.reason_code !== undefined && typeof value.reason_code !== "string") return;
  if (value.action !== "DECIDE") return value.lines === undefined && value.return_required === undefined ? value as unknown as ReturnAction : undefined;
  if (typeof value.reason_code !== "string" || !value.reason_code.trim() || new TextEncoder().encode(value.reason_code.trim()).length > 50 || typeof value.return_required !== "boolean" || !Array.isArray(value.lines) || !value.lines.length || value.lines.length > 100) return;
  const ids = new Set<string>();
  for (const line of value.lines) {
    if (!object(line) || Object.keys(line).some(key => !["return_case_line_id", "approved_quantity", "approved_amount_minor", "reason_code"].includes(key)) || typeof line.return_case_line_id !== "string" || !caseIdPattern.test(line.return_case_line_id) || ids.has(line.return_case_line_id)) return;
    ids.add(line.return_case_line_id);
    if (!Number.isSafeInteger(line.approved_quantity) || Number(line.approved_quantity) < 0 || Number(line.approved_quantity) > 2147483647 || !Number.isSafeInteger(line.approved_amount_minor) || Number(line.approved_amount_minor) < 0 || line.reason_code !== undefined && typeof line.reason_code !== "string") return;
    if (line.approved_quantity === 0 && line.approved_amount_minor !== 0) return;
  }
  return value as unknown as ReturnAction;
}
export function actionPermission(action: ReturnAction) { return action.action === "DECIDE" ? "RETURN_CASE_DECIDE" : "RETURN_CASE_REVIEW"; }
export function needsWaiver(action: ReturnAction) { return action.action === "DECIDE" && action.return_required === false && action.lines!.some(line => line.approved_quantity > 0); }
export function buildAction(detail: StaffReturnCase, action: ReturnAction["action"], note: string, reason: string, required: boolean, lines: DecisionDraftLine[]): ReturnAction {
  const allowed = action === "CLOSE_REJECTED" ? detail.status === "REJECTED" : action === "START_REVIEW" ? detail.status === "REQUESTED" : detail.status === "REVIEWING";
  if (!allowed) throw new Error("Trạng thái đã thay đổi. Hãy tải lại hồ sơ.");
  const approved = lines.some(line => line.approved_quantity > 0);
  const body = { action, expected_revision: detail.revision, note: note.trim(), ...(action === "DECIDE" ? { reason_code: reason.trim(), return_required: approved && required, lines } : {}) };
  if (!parseAction(body)) throw new Error("Kiểm tra lý do, số lượng và số tiền nguyên không âm; nội dung tối đa 2.000 byte.");
  if (action === "DECIDE") {
    const total = lines.reduce((sum, line) => sum + line.approved_amount_minor, 0);
    const exchange = detail.requested_resolution === "EXCHANGE_SAME_SKU";
    if (exchange && (total !== 0 || (approved && !required))) throw new Error("Đổi hàng yêu cầu thu hồi hàng cũ và không kèm hoàn tiền.");
    if (!Number.isSafeInteger(total) || !exchange && approved && total < 1) throw new Error("Hồ sơ được duyệt phải có tổng tiền dương và trong phạm vi số nguyên an toàn.");
    if (lines.length !== detail.lines.length) throw new Error("Quyết định phải bao gồm mọi dòng hàng.");
    for (const line of lines) {
      const source = detail.lines.find(item => item.case_line_id === line.return_case_line_id);
      if (!source || !Number.isSafeInteger(source.refundable_unit_ceiling_minor) || !Number.isSafeInteger(source.refundable_ceiling_minor) || line.approved_quantity > source.requested_quantity || !Number.isSafeInteger(line.approved_quantity * source.refundable_unit_ceiling_minor) || line.approved_amount_minor > line.approved_quantity * source.refundable_unit_ceiling_minor || line.approved_amount_minor > source.refundable_ceiling_minor) throw new Error("Dòng hàng vượt số lượng hoặc hạn mức Order đã chốt, hoặc số tiền ngoài phạm vi an toàn.");
    }
  }
  return body;
}
export interface PendingAction { key: string; body: string }
export function prepareAction(body: ReturnAction, previous?: PendingAction): PendingAction {
  const serialized = JSON.stringify(body);
  if (previous) { if (previous.body !== serialized) throw new Error("Cần xử lý yêu cầu đang chờ trước khi đổi quyết định."); return previous; }
  return { key: crypto.randomUUID(), body: serialized };
}
