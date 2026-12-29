import { orderIdPattern, parseOptionsJson } from "./options-model";

export interface CustomerIntakeCommand {
  order_id: string; requested_resolution: "RETURN_AND_REFUND" | "EXCHANGE_SAME_SKU"; reason_code: string; customer_note: string;
  lines: Array<{ order_line_id: string; quantity: number }>; evidence_file_ids: string[];
}
export interface CustomerIntakeReceipt {
  contract_version: "care-return-intake-receipt.v1"; case_id: string; order_id: string; created_at: string;
}
function fields(value: unknown, names: string[]): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === names.length && names.every(name => Object.hasOwn(value, name));
}
function text(value: unknown, limit: number, nonblank: boolean): value is string {
  return typeof value === "string" && !value.includes("\0") && (!nonblank || value.trim().length > 0) && new TextEncoder().encode(value).length <= limit;
}
function timestamp(value: string): boolean {
  const match = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/u.exec(value);
  if (!match || !Number.isFinite(Date.parse(value))) return false;
  const [year, month, day, hour, minute, second] = match.slice(1).map(Number);
  const days = [31, year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0) ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return year > 0 && month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1] && hour < 24 && minute < 60 && second < 60;
}
/** Validate but never rewrite a retry body. Reject lexical fractional/exponent quantities like native Go. */
export function parseCustomerIntakeCommand(raw: string): CustomerIntakeCommand {
  const value = parseOptionsJson(raw);
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] === '"') { i++; while (i < raw.length && raw[i] !== '"') { if (raw[i] === "\\") i++; i++; } }
    else if (/[-0-9]/u.test(raw[i])) {
      const token = /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/u.exec(raw.slice(i))?.[0];
      if (!token || !/^[1-9][0-9]*$/u.test(token)) throw new Error("Invalid intake quantity");
      i += token.length - 1;
    }
  }
  if (!fields(value, ["order_id", "requested_resolution", "reason_code", "customer_note", "lines", "evidence_file_ids"])
    || typeof value.order_id !== "string" || !orderIdPattern.test(value.order_id) || (value.requested_resolution !== "RETURN_AND_REFUND" && value.requested_resolution !== "EXCHANGE_SAME_SKU")
    || !text(value.reason_code, 50, true) || !text(value.customer_note, 2000, false)
    || !Array.isArray(value.lines) || value.lines.length < 1 || value.lines.length > 50
    || !Array.isArray(value.evidence_file_ids) || value.evidence_file_ids.length > 6) throw new Error("Invalid intake command");
  const lines = new Set<string>();
  for (const line of value.lines) {
    if (!fields(line, ["order_line_id", "quantity"]) || !text(line.order_line_id, 100, true) || lines.has(line.order_line_id)
      || !Number.isInteger(line.quantity) || Number(line.quantity) < 1 || Number(line.quantity) > 2147483647) throw new Error("Invalid intake line");
    lines.add(line.order_line_id);
  }
  const files = new Set<string>();
  for (const file of value.evidence_file_ids) {
    if (typeof file !== "string" || !orderIdPattern.test(file) || files.has(file)) throw new Error("Invalid intake evidence");
    files.add(file);
  }
  return value as unknown as CustomerIntakeCommand;
}
export function parseCustomerIntakeReceipt(raw: string, order: string): CustomerIntakeReceipt {
  const value = parseOptionsJson(raw);
  if (!orderIdPattern.test(order) || !fields(value, ["data"])) throw new Error("Invalid receipt");
  const data = value.data;
  if (!fields(data, ["contract_version", "case_id", "order_id", "created_at"])
    || data.contract_version !== "care-return-intake-receipt.v1" || data.order_id !== order
    || typeof data.case_id !== "string" || !orderIdPattern.test(data.case_id) || typeof data.created_at !== "string"
    || !timestamp(data.created_at)) throw new Error("Invalid receipt");
  return data as unknown as CustomerIntakeReceipt;
}
