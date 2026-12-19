import { caseIdPattern } from "../care-returns/model";
import { parseInspectionReceipt, timestamp, type InspectionReceipt } from "../care-returns/inspection-model";

export interface GoodsLine { case_line_id: string; received_quantity: number }
export interface GoodsCommand { scope_hash: string; lines: GoodsLine[]; reason: string }
export interface ApprovedLine { case_line_id: string; order_line_id: string; sku: string; approved_quantity: number }
export interface GoodsReceipt {
  contract_version: "inventory-return-goods-receipt.v1"; receipt_id: string; request_id: string;
  case_id: string; decision_id: string; decision_version: number; order_id: string; reverse_shipment_id: string;
  scope_hash: string; warehouse_id: string; received_by: string; status: "RECEIVED_PENDING_INSPECTION";
  revision: 1; lines: GoodsLine[]; received_at: string;
}
export interface GoodsContext {
  contract_version: "inventory-return-goods-context.v1"; registration: InspectionReceipt;
  warehouse_id: string; approved_lines: ApprovedLine[]; receipt: GoodsReceipt | null;
}
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const fields = (v: unknown, keys: string[]): v is Record<string, unknown> => object(v) && Object.keys(v).length === keys.length && keys.every(k => Object.hasOwn(v, k));
export const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
const integer = (v: unknown, min: number) => Number.isInteger(v) && Number(v) >= min && Number(v) <= 2147483647;
const text = (v: unknown, max: number): v is string => typeof v === "string" && v.length > 0 && v.trim() === v && !v.includes("\0") && new TextEncoder().encode(v).length <= max;
const label = (v: unknown): v is string => typeof v === "string" && !v.includes("\0") && new TextEncoder().encode(v).length <= 100;
function lines(v: unknown): v is GoodsLine[] {
  return Array.isArray(v) && v.length > 0 && v.length <= 50
    && v.every(l => fields(l, ["case_line_id", "received_quantity"]) && uuid(l.case_line_id) && integer(l.received_quantity, 0))
    && new Set(v.map(l => l.case_line_id)).size === v.length && v.some(l => l.received_quantity > 0);
}
export function validGoodsCommand(v: unknown): v is GoodsCommand {
  return fields(v, ["scope_hash", "lines", "reason"]) && typeof v.scope_hash === "string" && /^[0-9a-f]{64}$/u.test(v.scope_hash)
    && lines(v.lines) && text(v.reason, 1000);
}
export function parseGoodsReceipt(payload: unknown, request: string): GoodsReceipt {
  if (!fields(payload, ["data"])) throw new Error("Invalid envelope");
  const d = payload.data;
  if (!fields(d, ["contract_version", "receipt_id", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "received_by", "status", "revision", "lines", "received_at"])
    || !uuid(request) || d.request_id !== request || !uuid(d.receipt_id) || !uuid(d.case_id) || !uuid(d.decision_id) || !uuid(d.order_id) || !uuid(d.reverse_shipment_id)
    || !uuid(d.warehouse_id) || !uuid(d.received_by) || !integer(d.decision_version, 1) || d.revision !== 1
    || d.contract_version !== "inventory-return-goods-receipt.v1" || d.status !== "RECEIVED_PENDING_INSPECTION"
    || typeof d.scope_hash !== "string" || !/^[0-9a-f]{64}$/u.test(d.scope_hash) || !lines(d.lines) || !timestamp(d.received_at)) throw new Error("Invalid receipt");
  return d as unknown as GoodsReceipt;
}
export function bindReceipt(r: GoodsReceipt, c: GoodsContext, command?: GoodsCommand, owner?: string) {
  for (const key of ["request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash"] as const)
    if (r[key] !== c.registration[key]) throw new Error("Foreign scope");
  if (r.warehouse_id !== c.warehouse_id || Date.parse(r.received_at) < Date.parse(c.registration.created_at) || owner && r.received_by !== owner) throw new Error("Foreign receipt");
  if (r.lines.length !== c.approved_lines.length || r.lines.some(l => {
    const approved = c.approved_lines.find(a => a.case_line_id === l.case_line_id);
    return !approved || l.received_quantity > approved.approved_quantity;
  })) throw new Error("Foreign counts");
  if (command && (command.scope_hash !== r.scope_hash || command.lines.length !== r.lines.length || command.lines.some(l => !r.lines.some(a => a.case_line_id === l.case_line_id && a.received_quantity === l.received_quantity)))) throw new Error("Changed command");
  return r;
}
export function parseGoodsContext(payload: unknown, request: string): GoodsContext {
  if (!fields(payload, ["data"]) || !fields(payload.data, ["contract_version", "registration", "warehouse_id", "approved_lines", "receipt"])) throw new Error("Invalid context");
  const d = payload.data;
  if (d.contract_version !== "inventory-return-goods-context.v1" || !uuid(d.warehouse_id) || !object(d.registration)) throw new Error("Invalid context");
  const registration = parseInspectionReceipt({ data: d.registration }, String(d.registration.case_id));
  if (registration.request_id !== request || !uuid(request) || !Array.isArray(d.approved_lines) || d.approved_lines.length < 1 || d.approved_lines.length > 50
    || !d.approved_lines.every(l => fields(l, ["case_line_id", "order_line_id", "sku", "approved_quantity"]) && uuid(l.case_line_id) && text(l.order_line_id, 100) && label(l.sku) && integer(l.approved_quantity, 1))
    || new Set(d.approved_lines.map(l => l.case_line_id)).size !== d.approved_lines.length || new Set(d.approved_lines.map(l => l.order_line_id)).size !== d.approved_lines.length) throw new Error("Invalid approved lines");
  const result = { ...d, registration, receipt: null } as unknown as GoodsContext;
  if (d.receipt !== null) result.receipt = bindReceipt(parseGoodsReceipt({ data: d.receipt }, request), result);
  return result;
}
export function prepareGoodsCommand(c: GoodsContext, counts: Record<string, string>, reason: string): GoodsCommand {
  const command = { scope_hash: c.registration.scope_hash, reason: reason.trim(), lines: c.approved_lines.map(l => {
    const value = counts[l.case_line_id] ?? "";
    if (!/^(0|[1-9][0-9]{0,9})$/u.test(value) || Number(value) > l.approved_quantity) throw new Error("Nhập số lượng thực nhận nguyên từ 0 đến số lượng được duyệt cho mọi dòng.");
    return { case_line_id: l.case_line_id, received_quantity: Number(value) };
  }) };
  if (!validGoodsCommand(command) || c.receipt) throw new Error("Cần ít nhất một dòng thực nhận và lý do hợp lệ; không sửa biên nhận đã lưu.");
  return command;
}
