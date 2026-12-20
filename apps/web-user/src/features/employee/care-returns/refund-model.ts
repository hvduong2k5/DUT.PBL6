import { caseIdPattern } from "./model";
import { timestamp } from "./inspection-model";

export const refundStatuses = ["NOT_REQUIRED", "PENDING_APPROVAL", "APPROVED", "REQUESTED", "PROCESSING", "SUCCEEDED", "FAILED"] as const;
export type RefundStatus = (typeof refundStatuses)[number];
export interface RefundProjection {
  case_id: string; decision_id: string; status: RefundStatus; amount_minor: number; currency: string; attempts: number;
  failure_code?: string; order_refund_id?: string; requested_at?: string; completed_at?: string;
  history: Array<{from?: RefundStatus; to: RefundStatus; created_at: string}>;
}
const uuid = (v: unknown): v is string => typeof v === "string" && caseIdPattern.test(v);
const status = (v: unknown): v is RefundStatus => typeof v === "string" && (refundStatuses as readonly string[]).includes(v);
const integer = (v: unknown): v is number => Number.isSafeInteger(v) && Number(v) >= 0;
const optional = new Set(["failure_code", "order_refund_id", "requested_at", "completed_at"]);
export function parseRefund(value: unknown, id: string): RefundProjection {
  const bad = () => new Error("Trạng thái hoàn tiền không hợp lệ hoặc sai hồ sơ.");
  if (!uuid(id) || !value || typeof value !== "object" || Array.isArray(value) || Object.keys(value).join() !== "data") throw bad();
  const data = (value as {data: unknown}).data as Record<string, unknown>;
  if (!data || typeof data !== "object" || Array.isArray(data)) throw bad();
  const keys = new Set(Object.keys(data));
  for (const required of ["case_id", "decision_id", "status", "amount_minor", "currency", "attempts", "history"]) if (!keys.delete(required)) throw bad();
  if ([...keys].some(k => !optional.has(k))) throw bad();
  if (data.case_id !== id || !uuid(data.decision_id) || !status(data.status) || !integer(data.amount_minor) || typeof data.currency !== "string" || !/^[A-Z]{3}$/u.test(data.currency) || !integer(data.attempts)) throw bad();
  if ("failure_code" in data && !(typeof data.failure_code === "string" && /^[A-Z][A-Z0-9_]{0,63}$/u.test(data.failure_code))) throw bad();
  if ("order_refund_id" in data && !(typeof data.order_refund_id === "string" && /^[A-Za-z0-9_-]{1,64}$/u.test(data.order_refund_id))) throw bad();
  for (const field of ["requested_at", "completed_at"]) if (field in data && !timestamp(data[field])) throw bad();
  if (!Array.isArray(data.history) || data.history.length > 100) throw bad();
  for (const item of data.history as Array<Record<string, unknown>>) {
    if (!item || typeof item !== "object" || Object.keys(item).some(k => !["from", "to", "created_at"].includes(k)) || !status(item.to) || ("from" in item && !status(item.from)) || !timestamp(item.created_at)) throw bad();
  }
  return data as unknown as RefundProjection;
}
