export interface CareReturnSupplement { messageId: string; message: string; fileIds: string[]; occurredAt: string }
export interface CustomerRefund {
  amount_minor: number;
  currency: "VND";
  status: "NOT_REQUIRED" | "PENDING_APPROVAL" | "APPROVED" | "REQUESTED" | "PROCESSING" | "SUCCEEDED" | "FAILED";
}

const refundLabels: Record<CustomerRefund["status"], string> = {
  NOT_REQUIRED: "Không cần hoàn tiền",
  PENDING_APPROVAL: "Chờ xác nhận điều kiện hoàn tiền",
  APPROVED: "Đã duyệt, chờ chuyển yêu cầu sang kế toán",
  REQUESTED: "Đang chờ kế toán duyệt",
  PROCESSING: "Kế toán đang xử lý hoàn tiền",
  SUCCEEDED: "Đã hoàn tiền",
  FAILED: "Hoàn tiền chưa thành công. Vui lòng liên hệ CSKH."
};

export function refundProgress(refund?: CustomerRefund) {
  if (!refund) return null;
  const label = refundLabels[refund.status];
  if (!label || refund.currency !== "VND" || !Number.isSafeInteger(refund.amount_minor) || refund.amount_minor < 0) return "Chưa xác định được tình trạng hoàn tiền.";
  if (refund.status === "NOT_REQUIRED") return label;
  return label + " · " + refund.amount_minor.toLocaleString("vi-VN") + " ₫";
}

export interface CareReturnCase {
  refund?: CustomerRefund;
  case_id: string; case_number: string; order_id: string; status: string; revision: number;
  customer_note?: string; evidence_file_ids?: string[] | null; created_at: string; updated_at: string;
  lines: Array<{ case_line_id: string; product_name: string; requested_quantity: number }>;
  supplements: CareReturnSupplement[];
}
export const statusLabels: Record<string, string> = {
  REQUESTED: "Đã tiếp nhận", NEEDS_INFORMATION: "Cần bổ sung thông tin", REVIEWING: "Đang xem xét", APPROVED: "Đã duyệt",
  PARTIALLY_APPROVED: "Duyệt một phần", REJECTED: "Từ chối", IN_FULFILLMENT: "Đang xử lý hàng hoàn", COMPLETED: "Hoàn tất", CLOSED: "Đã đóng"
};
export function supplementBody(detail: CareReturnCase, message: string, fileIds: string[]) {
  if (detail.status !== "NEEDS_INFORMATION" || !Number.isSafeInteger(detail.revision) || detail.revision < 1) throw new Error("Hồ sơ không còn chờ bổ sung. Hãy tải lại.");
  const trimmed = message.trim();
  if (new TextEncoder().encode(trimmed).length > 2000 || !trimmed && !fileIds.length) throw new Error("Nhập nội dung không quá 2.000 byte hoặc chọn ảnh bằng chứng.");
  if (fileIds.length + (detail.evidence_file_ids?.length ?? 0) > 6 || new Set(fileIds).size !== fileIds.length) throw new Error("Mỗi hồ sơ có tối đa 6 tệp bằng chứng khác nhau.");
  return { expected_revision: detail.revision, message: trimmed, fileIds };
}
