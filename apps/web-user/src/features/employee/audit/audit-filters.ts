import type { AuditFilters, AuditOutcome } from "./types";

export const AUDIT_FILTER_KEYS = ["from", "to", "actor", "action", "outcome", "entityType", "entityId", "source", "requestId"] as const;
export type AuditFilterKey = (typeof AUDIT_FILTER_KEYS)[number];
export type AuditFilterDraft = Record<AuditFilterKey, string>;

export const EMPTY_AUDIT_DRAFT: AuditFilterDraft = {
  from: "", to: "", actor: "", action: "", outcome: "", entityType: "", entityId: "", source: "", requestId: ""
};

export function isAuditOutcome(value: string): value is AuditOutcome {
  return value === "SUCCESS" || value === "DENIED" || value === "FAILED";
}

export function filtersFromSearchParams(params: URLSearchParams): AuditFilters {
  const filters: AuditFilters = {};
  for (const key of AUDIT_FILTER_KEYS) {
    const value = params.get(key)?.trim();
    if (!value) continue;
    if (key === "outcome") {
      if (isAuditOutcome(value)) filters.outcome = value;
      continue;
    }
    filters[key] = value;
  }
  return filters;
}

export function draftFromFilters(filters: AuditFilters): AuditFilterDraft {
  return {
    from: filters.from ? toDateTimeLocal(filters.from) : "",
    to: filters.to ? toDateTimeLocal(filters.to) : "",
    actor: filters.actor ?? "",
    action: filters.action ?? "",
    outcome: filters.outcome ?? "",
    entityType: filters.entityType ?? "",
    entityId: filters.entityId ?? "",
    source: filters.source ?? "",
    requestId: filters.requestId ?? ""
  };
}

export function searchParamsFromDraft(draft: AuditFilterDraft, offset = 0): URLSearchParams {
  const params = new URLSearchParams();
  for (const key of AUDIT_FILTER_KEYS) {
    const value = draft[key].trim();
    if (!value) continue;
    if (key === "from" || key === "to") {
      const iso = fromDateTimeLocal(value);
      if (iso) params.set(key, iso);
      continue;
    }
    if (key === "outcome" && !isAuditOutcome(value)) continue;
    params.set(key, value);
  }
  if (offset > 0) params.set("offset", String(offset));
  return params;
}

export function offsetFromSearchParams(params: URLSearchParams): number {
  const value = params.get("offset") ?? "";
  return /^(0|[1-9][0-9]{0,8})$/u.test(value) ? Number(value) : 0;
}

export function toDateTimeLocal(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function fromDateTimeLocal(value: string): string | undefined {
  if (!value) return undefined;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
}
