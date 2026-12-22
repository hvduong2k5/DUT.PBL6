import type { EmployeeAccessDetail, EmployeeAccessSummary } from "../access/types";
import { CompanyApiError } from "./company-delivery";
import { validDispatchUuid } from "./company-dispatch";
import type { ShipmentSummary } from "./types";

export function beforeHandover(status: string) {
  return status === "CREATED" || status === "READY_FOR_HANDOVER";
}

export function internalShipments(items: ShipmentSummary[]) {
  return items
    .filter(
      (item) => item.providerCode === "INTERNAL" && item.codAmountVnd === 0 && validDispatchUuid(item.shipmentId),
    )
    .sort(
      (a, b) =>
        Number(beforeHandover(b.status)) - Number(beforeHandover(a.status)) ||
        b.updatedAt.localeCompare(a.updatedAt),
    );
}

export function canDrive(person: EmployeeAccessSummary) {
  return (
    validDispatchUuid(person.accountId) &&
    person.status === "ACTIVE" &&
    person.accessState === "ENABLED" &&
    person.effectivePermissionCodes.includes("SHIPMENT_EXECUTE")
  );
}

// The employee detail projection supplies localized scope labels. This is a UI
// eligibility check only. Shipping remains authoritative at submission time.
export function verifyDriver(person: EmployeeAccessDetail, expectedId: string) {
  return (
    person.accountId === expectedId &&
    canDrive(person) &&
    person.effectivePermissions.some(
      (p) => p.permissionCode === "SHIPMENT_EXECUTE" && p.scopeLabels.includes("Toàn hệ thống"),
    )
  );
}

const uuidInText = /[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}/gi;
export function readable(value: string) {
  return value
    .replace(uuidInText, "")
    .replace(/[-\s]+$/, "")
    .trim();
}

export function employeeName(person?: EmployeeAccessSummary) {
  return (
    (person && !person.displayName.includes("@") && readable(person.displayName)) ||
    (person?.employeeCode && readable(person.employeeCode)) ||
    "Nhân viên nội bộ"
  );
}

export function driverChoices(people: EmployeeAccessSummary[], currentId?: string) {
  const candidates = people
    .filter((person) => canDrive(person) && person.accountId !== currentId)
    .sort((a, b) => employeeName(a).localeCompare(employeeName(b), "vi"));
  return candidates.map((person, i) => {
    const name = employeeName(person);
    const suffix =
      person.employeeCode && person.employeeCode !== name
        ? readable(person.employeeCode)
        : candidates.some((other) => person !== other && employeeName(other) === name)
          ? [person.department, person.jobTitle, String(i + 1)].filter(Boolean).join(" · ")
          : "";
    return { id: person.accountId, label: suffix ? name + " · " + suffix : name };
  });
}

export function tripLabel(status: string) {
  const labels: Record<string, string> = {
    CREATING: "Đang tạo",
    CREATED: "Đã tạo",
    READY_FOR_HANDOVER: "Sẵn sàng bàn giao",
    HANDED_OVER: "Kho đã bàn giao",
    IN_TRANSIT: "Đang vận chuyển",
    OUT_FOR_DELIVERY: "Đang giao",
    DELIVERED: "Đã giao",
    DELIVERY_FAILED: "Giao chưa thành công",
    RETURNING: "Đang hoàn hàng",
    RETURNED: "Đã hoàn hàng",
    CANCELLED: "Đã hủy",
    CREATION_FAILED: "Tạo không thành công",
  };
  return labels[status] ?? "Chưa rõ trạng thái";
}

export function localTime(value: string) {
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "Chưa có thời gian";
  return date.toLocaleString("vi-VN", {
    timeZone: "Asia/Ho_Chi_Minh",
    hour: "2-digit",
    minute: "2-digit",
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  });
}

export function publicError(cause: unknown, fallback: string) {
  const status =
    cause instanceof CompanyApiError
      ? cause.status
      : cause && typeof cause === "object" && "status" in cause
        ? cause.status
        : undefined;
  switch (status) {
    case 401:
      return "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.";
    case 403:
      return "Bạn chưa được cấp quyền thực hiện thao tác này.";
    case 404:
      return "Không tìm thấy chuyến giao hoặc nhân viên. Hãy tải lại.";
    case 409:
      return "Dữ liệu đã thay đổi. Hãy tải lại trước khi tiếp tục.";
    case 422:
      return "Chuyến giao hoặc tài xế không còn đủ điều kiện. Hãy kiểm tra lại trước khi lưu.";
    case 429:
      return "Có quá nhiều yêu cầu. Bạn vui lòng thử lại sau ít phút.";
    default:
      return fallback;
  }
}
