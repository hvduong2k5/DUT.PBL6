import { orderIdPattern } from "./options-model";

export interface CustomerIntakeObservation {
  intake_id: string; created_at: string; local_state: "PENDING_LOCAL" | "CASE_COMMITTED" | "CANCELLED_LOCAL"; case_id?: string;
}
export interface CustomerIntakeHistory {
  contract_version: "care-customer-intakes.v1"; order_id: string; observed_at: string; order_admission_state: "NOT_QUERIED";
  items: CustomerIntakeObservation[]; has_more: boolean; next_after_intake_id?: string;
}
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const fields = (value: unknown, names: string[]): value is Record<string, unknown> => object(value) && Object.keys(value).length === names.length && names.every(name => Object.hasOwn(value, name));
const timestamp = (value: unknown) => typeof value === "string" && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/u.test(value) && Number.isFinite(Date.parse(value));
export function parseCustomerIntakeHistory(value: unknown, order: string, after = ""): CustomerIntakeHistory {
  if (!orderIdPattern.test(order) || after !== "" && !orderIdPattern.test(after) || !fields(value, ["data"]) || !object(value.data)) throw new Error("Invalid intake observations");
  const data = value.data;
  if (typeof data.has_more !== "boolean" || !fields(data, ["contract_version", "order_id", "observed_at", "order_admission_state", "items", "has_more", ...(data.has_more ? ["next_after_intake_id"] : [])])
    || data.order_id !== order || data.contract_version !== "care-customer-intakes.v1" || data.order_admission_state !== "NOT_QUERIED"
    || !timestamp(data.observed_at) || !Array.isArray(data.items) || data.items.length > 50 || data.has_more && data.items.length !== 50) throw new Error("Invalid intake observations");
  let previous = after;
  for (const item of data.items) {
    if (!object(item)) throw new Error("Invalid intake observations");
    const committed = item.local_state === "CASE_COMMITTED";
    if (!["PENDING_LOCAL", "CASE_COMMITTED", "CANCELLED_LOCAL"].includes(String(item.local_state))
      || !fields(item, ["intake_id", "created_at", "local_state", ...(committed ? ["case_id"] : [])])
      || typeof item.intake_id !== "string" || !orderIdPattern.test(item.intake_id) || item.intake_id <= previous
      || !timestamp(item.created_at) || committed && item.case_id !== item.intake_id) throw new Error("Invalid intake observations");
    previous = item.intake_id;
  }
  if (data.has_more && data.next_after_intake_id !== previous) throw new Error("Invalid intake observations");
  return data as unknown as CustomerIntakeHistory;
}
export function intakeHistoryError(status: number): string {
  if (status === 401) return "Vui lòng đăng nhập lại để tra cứu yêu cầu của bạn.";
  if (status === 403) return "Tài khoản không được phép tra cứu thông tin này.";
  if (status === 404) return "Tính năng tra cứu yêu cầu chưa khả dụng. Vui lòng liên hệ hỗ trợ.";
  if (status === 429) return "Bạn tra cứu quá nhanh. Vui lòng chờ rồi tải lại thủ công.";
  return "Chưa thể tra cứu yêu cầu. Kết quả chưa xác định; không gửi lại bằng mã mới. Vui lòng liên hệ hỗ trợ hoặc tải lại sau.";
}
