import { CouponApiError, type AdminCoupon, type CouponInput, type CouponListResult } from "./types";

async function request<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const response = await fetch(`/api/admin/coupons${path}`, {
    method: init.method ?? "GET",
    cache: "no-store",
    credentials: "include",
    headers: {
      Accept: "application/json",
      ...(init.body !== undefined ? { "Content-Type": "application/json" } : {})
    },
    body: init.body !== undefined ? JSON.stringify(init.body) : undefined
  });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json")
    ? await response.json().catch(() => ({})) : {};
  if (!response.ok) {
    throw new CouponApiError(
      response.status,
      typeof payload.code === "string" ? payload.code : "COUPON_REQUEST_FAILED",
      typeof payload.message === "string" ? payload.message : "Không thể xử lý mã giảm giá.",
      typeof payload.requestId === "string" ? payload.requestId : undefined
    );
  }
  return payload as T;
}

export const couponService = {
  list(limit: number, offset: number) {
    return request<CouponListResult>(`?limit=${limit}&offset=${offset}`);
  },
  async create(input: CouponInput) {
    return (await request<{ item: AdminCoupon }>("", { method: "POST", body: input })).item;
  },
  async update(couponId: string, input: CouponInput) {
    return (await request<{ item: AdminCoupon }>(`/${encodeURIComponent(couponId)}`, { method: "PUT", body: input })).item;
  },
  async publish(couponId: string) {
    return (await request<{ item: AdminCoupon }>(`/${encodeURIComponent(couponId)}/publish`, { method: "POST" })).item;
  },
  async pause(couponId: string, reason: string) {
    return (await request<{ item: AdminCoupon }>(`/${encodeURIComponent(couponId)}/pause`, { method: "POST", body: { reason } })).item;
  }
};
