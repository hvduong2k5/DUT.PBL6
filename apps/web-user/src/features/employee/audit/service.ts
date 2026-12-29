import { AuditApiError, type AuditEntryDetail, type AuditFilters, type AuditIntegrityResult, type AuditListResult } from "./types";

async function request<T>(path: string, params?: URLSearchParams): Promise<T> {
  const query = params?.toString();
  const response = await fetch(`/api/admin/audit${path}${query ? `?${query}` : ""}`, {
    cache: "no-store",
    credentials: "include",
    headers: { Accept: "application/json" }
  });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json().catch(() => ({})) : {};
  if (!response.ok) {
    throw new AuditApiError(
      response.status,
      typeof payload.code === "string" ? payload.code : "AUDIT_REQUEST_FAILED",
      typeof payload.message === "string" ? payload.message : "Không thể tải nhật ký kiểm toán.",
      typeof payload.requestId === "string" ? payload.requestId : undefined
    );
  }
  return payload as T;
}

function filterParams(filters: AuditFilters): URLSearchParams {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(filters)) {
    if (value) params.set(key, String(value));
  }
  return params;
}

export const auditService = {
  list(filters: AuditFilters, limit: number, offset: number) {
    const params = filterParams(filters);
    params.set("limit", String(limit));
    params.set("offset", String(offset));
    return request<AuditListResult>("", params);
  },
  history(entityType: string, entityId: string, limit: number, offset: number) {
    const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
    return request<AuditListResult>(`/entities/${encodeURIComponent(entityType)}/${encodeURIComponent(entityId)}`, params);
  },
  async detail(eventId: string) {
    const result = await request<{ item: AuditEntryDetail }>(`/events/${encodeURIComponent(eventId)}`);
    return result.item;
  },
  integrity(entityType: string, entityId: string) {
    return request<AuditIntegrityResult>("/integrity", new URLSearchParams({ entityType, entityId }));
  }
};
