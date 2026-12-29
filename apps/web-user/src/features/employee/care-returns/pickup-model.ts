import { caseIdPattern } from "./model";
import { parseIntakeCommand } from "./intake-model";

export interface PickupStatus {
  case_id: string; decision_id: string; status: "PENDING" | "CONFIRMED" | "REVIEW_REQUIRED";
  revision: number; attempts: number; next_attempt_at: string;
  failure_code?: "SHIPPING_UNAVAILABLE" | "SHIPPING_CONFLICT" | "RETRY_EXHAUSTED";
  confirmed_at?: string;
}
export interface PendingPickupCommand { id: string; decision: string; key: string; body: string }
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const timestamp = (value: unknown) => typeof value === "string" && /^\d{4}-\d\d-\d\dT/u.test(value) && Number.isFinite(Date.parse(value));

// Scan complete string tokens after JSON validation: escaped names are decoded,
// but text inside string values is never mistaken for an object property.
export function parsePickupJson(text: string): unknown {
  const value: unknown = JSON.parse(text); const stack: Set<string>[] = [];
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "{") stack.push(new Set());
    else if (text[i] === "}") stack.pop();
    else if (text[i] === '"') {
      const start = i++;
      while (i < text.length && text[i] !== '"') { if (text[i] === "\\") i++; i++; }
      let next = i + 1; while (next < text.length && /\s/u.test(text[next])) next++;
      if (text[next] === ":") {
        const key: string = JSON.parse(text.slice(start, i + 1)); const keys = stack.at(-1);
        if (!keys || keys.has(key)) throw new Error("Duplicate JSON field"); keys.add(key);
      }
    }
  }
  return value;
}
export function validPickupCommand(value: unknown) {
  const command = parseIntakeCommand(value, true);
  return !!command && Number(command.expected_revision) < 2147483647;
}
export function parsePickupStatus(value: unknown, id: string, decision?: string): PickupStatus {
  if (!object(value) || Object.keys(value).length !== 1 || !object(value.data)) throw new Error("Invalid pickup status");
  const data = value.data;
  if (Object.keys(data).some(key => !["case_id", "decision_id", "status", "revision", "attempts", "next_attempt_at", "failure_code", "confirmed_at"].includes(key))
    || !caseIdPattern.test(id) || data.case_id !== id || typeof data.decision_id !== "string" || !caseIdPattern.test(data.decision_id) || decision && data.decision_id !== decision
    || !["PENDING", "CONFIRMED", "REVIEW_REQUIRED"].includes(String(data.status))
    || !Number.isSafeInteger(data.revision) || Number(data.revision) < 1 || Number(data.revision) > 2147483647
    || !Number.isInteger(data.attempts) || Number(data.attempts) < 0 || Number(data.attempts) > 8 || !timestamp(data.next_attempt_at)
    || (data.status === "CONFIRMED") !== Object.hasOwn(data, "confirmed_at") || Object.hasOwn(data, "confirmed_at") && !timestamp(data.confirmed_at)
    || data.status === "CONFIRMED" && Object.hasOwn(data, "failure_code") || data.status === "REVIEW_REQUIRED" && !Object.hasOwn(data, "failure_code")
    || Object.hasOwn(data, "failure_code") && !["SHIPPING_UNAVAILABLE", "SHIPPING_CONFLICT", "RETRY_EXHAUSTED"].includes(String(data.failure_code))) throw new Error("Invalid pickup status");
  return data as unknown as PickupStatus;
}
export function preparePickupCommand(id: string, reason: string, confirmed: boolean, status: PickupStatus): PendingPickupCommand {
  if (!caseIdPattern.test(id) || !caseIdPattern.test(status.decision_id) || !confirmed || status.case_id !== id || status.status !== "REVIEW_REQUIRED") throw new Error("Tra cứu đúng hồ sơ và xác nhận đối soát trước khi retry.");
  const command = { reason: reason.trim(), expected_revision: status.revision };
  if (!validPickupCommand(command)) throw new Error("Lý do hoặc phiên bản không hợp lệ.");
  return { id, decision: status.decision_id, key: crypto.randomUUID(), body: JSON.stringify(command) };
}
