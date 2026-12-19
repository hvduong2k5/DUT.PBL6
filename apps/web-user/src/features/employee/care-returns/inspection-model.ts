import { caseIdPattern } from "./model";
import { parsePickupJson } from "./pickup-model";

export interface InspectionScope { id: string; decision: string; version: number; order: string; shipment: string }
export interface InspectionReceipt {
  contract_version: "inventory-return-inspection-receipt.v1"; request_id: string; case_id: string;
  decision_id: string; decision_version: number; order_id: string; reverse_shipment_id: string;
  scope_hash: string; status: "REQUESTED"; revision: 1; created_at: string;
}
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
export function timestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const m = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.\d{1,9})?(Z|([+-])(\d\d):(\d\d))$/u.exec(value);
  if (!m) return false;
  const year = Number(m[1]); const month = Number(m[2]); const day = Number(m[3]);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return year > 0 && month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1]
    && Number(m[4]) <= 23 && Number(m[5]) <= 59 && Number(m[6]) <= 59
    && (m[7] === "Z" || Number(m[9]) <= 23 && Number(m[10]) <= 59)
    && Number.isFinite(Date.parse(value)) && Date.parse(value) !== -62135596800000 && Date.parse(value) <= Date.now() + 60000;
}
export function validInspectionCommand(value: unknown): value is { decision_id: string } {
  return object(value) && Object.keys(value).length === 1 && uuid(value.decision_id);
}
export function inspectionScope(value: unknown, id: string): InspectionScope {
  if (!object(value) || !uuid(id) || value.case_id !== id || !uuid(value.order_id) || !uuid(value.reverse_shipment_id)
    || !["APPROVED", "PARTIALLY_APPROVED", "IN_FULFILLMENT"].includes(String(value.status)) || !object(value.decision)) throw new Error("Hồ sơ cần quyết định trả hàng đã duyệt và mã chuyến hoàn hợp lệ.");
  const d = value.decision;
  if (!uuid(d.decision_id) || !Number.isInteger(d.decision_version) || Number(d.decision_version) < 1 || Number(d.decision_version) > 2147483647
    || d.return_required !== true || !["APPROVED", "PARTIALLY_APPROVED"].includes(String(d.outcome))) throw new Error("Quyết định chưa đủ điều kiện đăng ký kiểm nhận.");
  return { id, decision: d.decision_id, version: Number(d.decision_version), order: value.order_id, shipment: value.reverse_shipment_id };
}
export function parseInspectionReceipt(value: unknown, id: string, decision?: string, scope?: InspectionScope): InspectionReceipt {
  if (!object(value) || Object.keys(value).length !== 1 || !object(value.data)) throw new Error("Biên nhận không hợp lệ.");
  const d = value.data;
  const fields = ["contract_version", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "status", "revision", "created_at"];
  if (Object.keys(d).length !== fields.length || Object.keys(d).some(k => !fields.includes(k)) || !uuid(id) || d.case_id !== id
    || !uuid(d.request_id) || !uuid(d.decision_id) || !uuid(d.order_id) || !uuid(d.reverse_shipment_id)
    || decision !== undefined && d.decision_id !== decision || d.contract_version !== "inventory-return-inspection-receipt.v1"
    || d.status !== "REQUESTED" || d.revision !== 1 || !Number.isInteger(d.decision_version) || Number(d.decision_version) < 1 || Number(d.decision_version) > 2147483647
    || typeof d.scope_hash !== "string" || !/^[0-9a-f]{64}$/u.test(d.scope_hash) || !timestamp(d.created_at)
    || scope && (scope.id !== id || d.decision_id !== scope.decision || d.decision_version !== scope.version || d.order_id !== scope.order || d.reverse_shipment_id !== scope.shipment)) throw new Error("Biên nhận sai phạm vi hoặc không hợp lệ; giữ nguyên yêu cầu gốc.");
  return d as unknown as InspectionReceipt;
}
export async function readInspectionJson(response: Response, limit = 8192): Promise<unknown> {
  if (!/^application\/json(?:\s*;|$)/iu.test(response.headers.get("content-type") ?? "") || !response.body) throw new Error("Phản hồi không hợp lệ.");
  const reader = response.body.getReader(); const chunks: Uint8Array[] = []; let length = 0;
  try {
    while (true) { const part = await reader.read(); if (part.done) break; length += part.value.length; if (length > limit) { await reader.cancel(); throw new Error("Phản hồi vượt giới hạn."); } chunks.push(part.value); }
  } finally { reader.releaseLock(); }
  const bytes = new Uint8Array(length); let offset = 0;
  for (const part of chunks) { bytes.set(part, offset); offset += part.length; }
  return parsePickupJson(new TextDecoder("utf-8", { fatal: true }).decode(bytes));
}
