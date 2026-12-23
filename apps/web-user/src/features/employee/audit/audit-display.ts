import type { AuditOutcome } from "./types";

const DATE_TIME = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });

export function formatAuditTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : DATE_TIME.format(date);
}

export function auditOutcomeLabel(outcome: AuditOutcome | null): string {
  if (outcome === "SUCCESS") return "Thành công";
  if (outcome === "DENIED") return "Bị từ chối";
  if (outcome === "FAILED") return "Thất bại";
  return "Không xác định";
}
