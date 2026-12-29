export const orderIdPattern = /^(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u;
export interface ReturnOptions {
  contract_version: "care-return-options.v1"; order_id: string; captured_at: string; eligibility_expires_at: string;
  resolution: "RETURN_AND_REFUND"; max_requested_lines: 50; max_evidence_files: 6;
  lines: Array<{ order_line_id: string; sku: string; product_name: string; purchased_quantity: number; order_reported_available_quantity: number }>;
}
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const fields = (value: unknown, names: string[]): value is Record<string, unknown> => object(value) && Object.keys(value).length === names.length && names.every(name => Object.hasOwn(value, name));
const text = (value: unknown, min: number, max: number) => typeof value === "string" && value.length >= min && value.length <= max;
const timestamp = (value: unknown): value is string => typeof value === "string" && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/u.test(value) && Number.isFinite(Date.parse(value));

// Reject ambiguous duplicate keys, including escaped spellings, before projection.
export function parseOptionsJson(input: string): unknown {
  const value: unknown = JSON.parse(input); const stack: Set<string>[] = [];
  for (let i = 0; i < input.length; i++) {
    if (input[i] === "{") stack.push(new Set());
    else if (input[i] === "}") stack.pop();
    else if (input[i] === '"') {
      const start = i++;
      while (i < input.length && input[i] !== '"') { if (input[i] === "\\") i++; i++; }
      let next = i + 1; while (next < input.length && /\s/u.test(input[next])) next++;
      if (input[next] === ":") {
        const key: string = JSON.parse(input.slice(start, i + 1)); const keys = stack.at(-1);
        if (!keys || keys.has(key)) throw new Error("Duplicate JSON field"); keys.add(key);
      }
    }
  }
  return value;
}
export function parseReturnOptions(value: unknown, orderId: string): ReturnOptions {
  if (!orderIdPattern.test(orderId) || !fields(value, ["data"])) throw new Error("Invalid preparation response");
  const data = value.data;
  if (!fields(data, ["contract_version", "order_id", "captured_at", "eligibility_expires_at", "resolution", "max_requested_lines", "max_evidence_files", "lines"])
    || data.order_id !== orderId || data.contract_version !== "care-return-options.v1" || data.resolution !== "RETURN_AND_REFUND"
    || data.max_requested_lines !== 50 || data.max_evidence_files !== 6 || !timestamp(data.captured_at) || !timestamp(data.eligibility_expires_at)
    || Date.parse(data.eligibility_expires_at) <= Date.parse(data.captured_at) || !Array.isArray(data.lines) || data.lines.length > 200) throw new Error("Invalid preparation response");
  const ids = new Set<string>();
  for (const line of data.lines) {
    if (!fields(line, ["order_line_id", "sku", "product_name", "purchased_quantity", "order_reported_available_quantity"])
      || !text(line.order_line_id, 1, 100) || !text(line.sku, 0, 100) || !text(line.product_name, 0, 255)
      || ids.has(String(line.order_line_id)) || !Number.isSafeInteger(line.purchased_quantity) || Number(line.purchased_quantity) < 1
      || !Number.isSafeInteger(line.order_reported_available_quantity) || Number(line.order_reported_available_quantity) < 1
      || Number(line.order_reported_available_quantity) > Number(line.purchased_quantity)) throw new Error("Invalid preparation response");
    ids.add(String(line.order_line_id));
  }
  return data as unknown as ReturnOptions;
}
export function optionsError(status: number): string {
  if (status === 401) return "Vui lòng đăng nhập lại để xem đơn hàng của bạn.";
  if (status === 403) return "Tài khoản không được phép xem thông tin này.";
  if (status === 404) return "Không tìm thấy đơn hàng có thể chuẩn bị trả hàng. Kiểm tra mã đơn hoặc liên hệ hỗ trợ.";
  if (status === 409) return "Thông tin hoặc thời hạn trả hàng đã thay đổi. Hãy tra cứu lại hoặc liên hệ hỗ trợ.";
  if (status === 429) return "Bạn tra cứu quá nhanh. Vui lòng chờ rồi thử lại.";
  return "Chưa thể tải thông tin chuẩn bị trả hàng. Vui lòng thử lại sau.";
}
