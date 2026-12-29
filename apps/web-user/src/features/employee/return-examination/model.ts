import { timestamp } from "../care-returns/inspection-model";
import { parseGoodsContext, uuid, type GoodsContext, type GoodsReceipt } from "../return-goods/model";

export interface ExaminationLine { case_line_id: string; intact_quantity: number; damaged_quantity: number; undetermined_quantity: number }
export interface ExaminationCommand { scope_hash: string; goods_receipt_id: string; lines: ExaminationLine[]; reason: string }
export interface Examination {
  contract_version: "inventory-return-examination.v1"; inspection_id: string; request_id: string; goods_receipt_id: string;
  case_id: string; decision_id: string; decision_version: number; order_id: string; reverse_shipment_id: string;
  scope_hash: string; warehouse_id: string; inspected_by: string; status: "RECORDED_PENDING_DISPOSITION";
  disposition: "QUARANTINE"; revision: 1; lines: ExaminationLine[]; recorded_at: string;
}
export interface ExaminationContext extends Omit<GoodsContext, "contract_version" | "receipt"> {
  contract_version: "inventory-return-examination-context.v1"; goods_receipt: GoodsReceipt; examination: Examination | null;
}
type Counts = Record<string, { intact: string; damaged: string; undetermined: string }>;
export type ExaminationCounts = Counts;
const fields = (v: unknown, keys: string[]): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v)
  && Object.keys(v).length === keys.length && keys.every(k => Object.hasOwn(v, k));
const integer = (v: unknown, min = 0) => Number.isInteger(v) && Number(v) >= min && Number(v) <= 2147483647;
const hash = (v: unknown) => typeof v === "string" && /^[0-9a-f]{64}$/u.test(v);
const sum = (l: ExaminationLine) => l.intact_quantity + l.damaged_quantity + l.undetermined_quantity;
function lines(v: unknown): v is ExaminationLine[] {
  return Array.isArray(v) && v.length > 0 && v.length <= 50
    && v.every(l => fields(l, ["case_line_id", "intact_quantity", "damaged_quantity", "undetermined_quantity"]) && uuid(l.case_line_id)
      && integer(l.intact_quantity) && integer(l.damaged_quantity) && integer(l.undetermined_quantity) && sum(l as unknown as ExaminationLine) <= 2147483647)
    && new Set(v.map(l => l.case_line_id)).size === v.length && v.some(l => sum(l) > 0);
}
export function validExaminationCommand(v: unknown): v is ExaminationCommand {
  return fields(v, ["scope_hash", "goods_receipt_id", "lines", "reason"]) && hash(v.scope_hash) && uuid(v.goods_receipt_id) && lines(v.lines)
    && typeof v.reason === "string" && v.reason.trim().length > 0 && v.reason.trim() === v.reason && !v.reason.includes("\0") && new TextEncoder().encode(v.reason).length <= 1000;
}
export function parseExamination(payload: unknown, request: string): Examination {
  if (!fields(payload, ["data"])) throw new Error("Invalid envelope");
  const d = payload.data;
  if (!fields(d, ["contract_version", "inspection_id", "request_id", "goods_receipt_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "inspected_by", "status", "disposition", "revision", "lines", "recorded_at"])
    || !uuid(request) || d.request_id !== request || !uuid(d.inspection_id) || !uuid(d.goods_receipt_id) || !uuid(d.case_id) || !uuid(d.decision_id) || !uuid(d.order_id) || !uuid(d.reverse_shipment_id)
    || !uuid(d.warehouse_id) || !uuid(d.inspected_by) || !integer(d.decision_version, 1) || !hash(d.scope_hash) || d.revision !== 1
    || d.contract_version !== "inventory-return-examination.v1" || d.status !== "RECORDED_PENDING_DISPOSITION" || d.disposition !== "QUARANTINE" || !lines(d.lines) || !timestamp(d.recorded_at)) throw new Error("Invalid examination");
  return d as unknown as Examination;
}
export function matchesCommand(r: Examination, command: ExaminationCommand, owner: string) {
  return r.inspected_by === owner && r.goods_receipt_id === command.goods_receipt_id && r.scope_hash === command.scope_hash
    && r.lines.length === command.lines.length && command.lines.every(l => r.lines.some(a => a.case_line_id === l.case_line_id && a.intact_quantity === l.intact_quantity && a.damaged_quantity === l.damaged_quantity && a.undetermined_quantity === l.undetermined_quantity));
}
export function bindExamination(r: Examination, c: ExaminationContext, command?: ExaminationCommand, owner?: string) {
  for (const k of ["request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash"] as const)
    if (r[k] !== c.registration[k]) throw new Error("Foreign scope");
  if (r.warehouse_id !== c.warehouse_id || r.goods_receipt_id !== c.goods_receipt.receipt_id || Date.parse(r.recorded_at) < Date.parse(c.goods_receipt.received_at)
    || owner && r.inspected_by !== owner || r.lines.length !== c.goods_receipt.lines.length
    || r.lines.some(l => !c.goods_receipt.lines.some(a => a.case_line_id === l.case_line_id && sum(l) === a.received_quantity))
    || command && !matchesCommand(r, command, owner ?? r.inspected_by)) throw new Error("Foreign observation");
  return r;
}
export function parseExaminationContext(payload: unknown, request: string): ExaminationContext {
  if (!fields(payload, ["data"]) || !fields(payload.data, ["contract_version", "registration", "warehouse_id", "approved_lines", "goods_receipt", "examination"])) throw new Error("Invalid context");
  const d = payload.data;
  if (d.contract_version !== "inventory-return-examination-context.v1" || d.goods_receipt === null) throw new Error("No custody");
  const custody = parseGoodsContext({ data: { contract_version: "inventory-return-goods-context.v1", registration: d.registration, warehouse_id: d.warehouse_id, approved_lines: d.approved_lines, receipt: d.goods_receipt } }, request);
  const result = { ...d, registration: custody.registration, goods_receipt: custody.receipt! } as unknown as ExaminationContext;
  if (d.examination !== null) result.examination = bindExamination(parseExamination({ data: d.examination }, request), result);
  return result;
}
export function prepareExaminationCommand(c: ExaminationContext, counts: Counts, reason: string): ExaminationCommand {
  const command = { scope_hash: c.registration.scope_hash, goods_receipt_id: c.goods_receipt.receipt_id, reason: reason.trim(), lines: c.goods_receipt.lines.map(l => {
    const raw = counts[l.case_line_id];
    if (!raw || [raw.intact, raw.damaged, raw.undetermined].some(v => !/^(0|[1-9][0-9]{0,9})$/u.test(v))) throw new Error("Nhập số nguyên không âm cho cả ba nhóm của mọi dòng, kể cả dòng thực nhận 0.");
    const result = { case_line_id: l.case_line_id, intact_quantity: Number(raw.intact), damaged_quantity: Number(raw.damaged), undetermined_quantity: Number(raw.undetermined) };
    if (sum(result) !== l.received_quantity) throw new Error("Tổng ba nhóm phải bằng thực nhận, không phải số lượng duyệt.");
    return result;
  }) };
  if (!validExaminationCommand(command) || c.examination) throw new Error("Cần lý do hợp lệ; không sửa kết quả bất biến đã lưu.");
  return command;
}
