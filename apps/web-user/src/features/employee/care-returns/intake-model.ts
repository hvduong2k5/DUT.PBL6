import { caseIdPattern } from "./model";

export interface IntakeStatus {
  case_id: string; status: "PENDING" | "CONFIRMED" | "REVIEW_REQUIRED";
  revision: number; attempts: number; next_attempt_at: string;
  failure_code?: "ORDER_UNAVAILABLE" | "ORDER_CONFLICT" | "RETRY_EXHAUSTED";
  confirmed_at?: string;
}
export interface IntakeCommand { reason: string; expected_revision?: number }
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const timestamp = (value: unknown) => typeof value === "string" && /^\d{4}-\d\d-\d\dT/u.test(value) && Number.isFinite(Date.parse(value));
export function parseIntakeCommand(value: unknown, retry: boolean): IntakeCommand | null {
  if (!object(value) || Object.keys(value).some(key => !(retry ? ["reason", "expected_revision"] : ["reason"]).includes(key))
    || typeof value.reason !== "string" || !value.reason.trim() || [...value.reason].length > 2000 || value.reason.includes("\0")
    || retry && (!Number.isSafeInteger(value.expected_revision) || Number(value.expected_revision) < 1 || Number(value.expected_revision) > 2147483647)) return null;
  return value as unknown as IntakeCommand;
}
export function parseIntakeStatus(value: unknown, id: string): IntakeStatus {
  if (!object(value) || Object.keys(value).length !== 1 || !object(value.data)) throw new Error("Invalid intake status");
  const data = value.data;
  if (Object.keys(data).some(key => !["case_id", "status", "revision", "attempts", "next_attempt_at", "failure_code", "confirmed_at"].includes(key))
    || data.case_id !== id || !caseIdPattern.test(id) || !["PENDING", "CONFIRMED", "REVIEW_REQUIRED"].includes(String(data.status))
    || !Number.isSafeInteger(data.revision) || Number(data.revision) < 1 || Number(data.revision) > 2147483647
    || !Number.isInteger(data.attempts) || Number(data.attempts) < 0 || Number(data.attempts) > 8 || !timestamp(data.next_attempt_at)
    || (data.status === "CONFIRMED") !== Object.hasOwn(data, "confirmed_at")
    || Object.hasOwn(data, "confirmed_at") && !timestamp(data.confirmed_at)
    || Object.hasOwn(data, "failure_code") && !["ORDER_UNAVAILABLE", "ORDER_CONFLICT", "RETRY_EXHAUSTED"].includes(String(data.failure_code))) throw new Error("Invalid intake status");
  return data as unknown as IntakeStatus;
}
export interface PendingIntakeCommand { id: string; retry: boolean; key: string; body: string }
export function prepareIntakeCommand(id: string, reason: string, confirmed: boolean, status?: IntakeStatus): PendingIntakeCommand {
  if (!caseIdPattern.test(id) || !confirmed || status && (status.case_id !== id || status.status !== "REVIEW_REQUIRED")) throw new Error("Kiểm tra mã intake, trạng thái và xác nhận trước khi gửi.");
  const command = { reason: reason.trim(), ...(status ? { expected_revision: status.revision } : {}) };
  if (!parseIntakeCommand(command, !!status)) throw new Error("Lý do phải có từ 1 đến 2000 ký tự.");
  return { id, retry: !!status, key: crypto.randomUUID(), body: JSON.stringify(command) };
}
