import type { TraceabilityRecord } from "./types";

/** A successful HTTP response alone is not evidence of a public trace record. */
export function isPublicTraceRecord(value: unknown, qrCode: string): value is TraceabilityRecord {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const row = value as Record<string, unknown>;
  const text = (key: string) => typeof row[key] === "string" && Boolean(row[key].trim());
  const date = (key: string) => {
    const raw = row[key];
    if (typeof raw !== "string" || !/^\d{4}-\d{2}-\d{2}$/u.test(raw)) return false;
    const parsed = new Date(`${raw}T00:00:00Z`);
    return !Number.isNaN(parsed.valueOf()) && parsed.toISOString().slice(0, 10) === raw;
  };
  return row.qr_code === qrCode
    && ["product_name", "batch_code", "ocop_certificate_no", "workshop_location", "raw_materials_origin"].every(text)
    && Number.isInteger(row.ocop_star) && Number(row.ocop_star) >= 1 && Number(row.ocop_star) <= 5
    && date("production_date") && date("expiry_date")
    && ["artisan_name", "food_safety_cert"].every(key => row[key] === null || typeof row[key] === "string")
    && ["producer", "process"].every(key => row[key] === undefined || typeof row[key] === "string")
    && (row.crafting_video_url === undefined || row.crafting_video_url === null || typeof row.crafting_video_url === "string");
}
