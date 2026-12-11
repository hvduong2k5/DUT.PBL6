import type { SupportTicketDetail, SupportTicketList } from "./types";
import { AdminSupportApiError } from "./types";
async function request<T>(path: string, body?: object, key?: string): Promise<T> {
  const response = await fetch(`/api/admin/support${path}`, { method: body ? "POST" : "GET", cache: "no-store", credentials: "include",
    headers: body ? { "Content-Type": "application/json", "Idempotency-Key": key! } : undefined, body: body ? JSON.stringify(body) : undefined });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json() : {};
  if (!response.ok) throw new AdminSupportApiError(response.status, payload);
  return payload as T;
}
export const adminSupportService = {
  tickets(cursor?: string) { return request<SupportTicketList>("/tickets" + (cursor ? "?cursor=" + encodeURIComponent(cursor) : "")); },
  ticket(id: string) { return request<SupportTicketDetail>(`/tickets/${encodeURIComponent(id)}`); },
  action(id: string, action: string, body: object, key: string) { return request<unknown>(`/tickets/${encodeURIComponent(id)}/${action}`, body, key); },
};
