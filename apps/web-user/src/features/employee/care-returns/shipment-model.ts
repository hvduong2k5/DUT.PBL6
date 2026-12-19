import { caseIdPattern } from "./model";

export const shipmentStatusLabels = {
  CREATING: "Đang tạo chuyến",
  CREATED: "Đã tạo chuyến",
  CREATION_FAILED: "Tạo chuyến thất bại",
} as const;
export interface ReturnShipmentStatus {
  return_shipment_id: string;
  status: keyof typeof shipmentStatusLabels;
  revision: number;
}
function object(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}
export function parseShipmentStatus(value: unknown, expectedId?: string): ReturnShipmentStatus | null {
  const invalid = () => new Error("Phản hồi trạng thái chuyến hoàn không hợp lệ. Tải lại hồ sơ trước khi thử lại.");
  if (!object(value) || Object.keys(value).length !== 1 || !("data" in value)) throw invalid();
  if (value.data === null) {
    if (expectedId) throw invalid();
    return null;
  }
  const data = value.data;
  if (!object(data) || Object.keys(data).length !== 3 || typeof data.return_shipment_id !== "string" || !caseIdPattern.test(data.return_shipment_id)
    || expectedId && data.return_shipment_id !== expectedId
    || typeof data.status !== "string" || !Object.hasOwn(shipmentStatusLabels, data.status)
    || !Number.isSafeInteger(data.revision) || Number(data.revision) < 1) throw invalid();
  return { return_shipment_id: data.return_shipment_id, status: data.status as ReturnShipmentStatus["status"], revision: Number(data.revision) };
}
