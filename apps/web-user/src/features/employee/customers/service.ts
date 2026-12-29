import { CustomerApiError, type AdminCustomer, type CustomerListResult, type CustomerStatus } from "./types";

async function request<T>(path: string): Promise<T> {
  const response = await fetch(`/api/admin/customers${path}`, {
    cache: "no-store",
    credentials: "include",
    headers: { Accept: "application/json" }
  });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json")
    ? await response.json().catch(() => ({})) : {};
  if (!response.ok) {
    throw new CustomerApiError(
      response.status,
      typeof payload.code === "string" ? payload.code : "CUSTOMER_REQUEST_FAILED",
      typeof payload.message === "string" ? payload.message : "Không thể tải danh sách khách hàng.",
      typeof payload.requestId === "string" ? payload.requestId : undefined
    );
  }
  return payload as T;
}

export const customerService = {
  list(options: { q?: string; status?: CustomerStatus | ""; limit: number; offset: number }) {
    const params = new URLSearchParams({ limit: String(options.limit), offset: String(options.offset) });
    if (options.q?.trim()) params.set("q", options.q.trim());
    if (options.status) params.set("status", options.status);
    return request<CustomerListResult>(`?${params.toString()}`);
  },
  async detail(customerId: string) {
    return (await request<{ item: AdminCustomer }>(`/${encodeURIComponent(customerId)}`)).item;
  }
};
