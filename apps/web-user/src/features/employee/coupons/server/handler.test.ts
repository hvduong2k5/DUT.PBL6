import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { handleCoupons, parseCouponRoute, validateCouponInput } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn()
}));

const COUPON_ID = "00000000-0000-4000-8000-000000000001";
const ROW = {
  id: COUPON_ID, code: "HUE10", discount_type: "PERCENTAGE", discount_value: 10,
  max_discount_amount: 50000, minimum_order_amount: 200000,
  max_redemptions: 100, max_redemptions_per_customer: 1,
  starts_at: "2026-12-25T00:00:00Z", ends_at: "2027-01-25T00:00:00Z",
  status: "DRAFT", created_at: "2026-12-25T00:00:00Z", updated_at: "2026-12-25T00:00:00Z",
  assigned_customer_id: "must-not-leak"
};

function session(permissions: string[], grants?: unknown) {
  return {
    permissions,
    ...(grants ? { permissionGrants: grants } : {}),
    scopes: []
  } as unknown as EmployeeSession;
}

function request(path = "", init: { method?: string; body?: unknown; origin?: string } = {}) {
  return new NextRequest(`https://store.test/api/admin/coupons${path}`, {
    method: init.method ?? "GET",
    headers: {
      Cookie: "oma_access_token=staff-token",
      Origin: init.origin ?? "https://store.test",
      ...(init.body !== undefined ? { "Content-Type": "application/json" } : {})
    },
    body: init.body !== undefined ? JSON.stringify(init.body) : undefined
  });
}

const INPUT = {
  code: "hue10", discountType: "PERCENTAGE", discountValue: 10,
  maxDiscountAmount: 50000, minimumOrderAmount: 200000,
  maxRedemptions: 100, maxRedemptionsPerCustomer: 1,
  startsAt: "2026-12-25T00:00:00.000Z", endsAt: "2027-01-25T00:00:00.000Z"
};

describe("Coupons BFF handler", () => {
  beforeEach(() => {
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["PROMOTION_VIEW", "PROMOTION_MANAGE"],
      [
        { permissionCode: "PROMOTION_VIEW", scopeType: "GLOBAL", scopeId: null },
        { permissionCode: "PROMOTION_MANAGE", scopeType: "GLOBAL", scopeId: null }
      ]
    ));
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("allowlists only the backend coupon routes", () => {
    expect(parseCouponRoute("GET", [])).toEqual({ kind: "list" });
    expect(parseCouponRoute("POST", [])).toEqual({ kind: "create" });
    expect(parseCouponRoute("PUT", [COUPON_ID])).toEqual({ kind: "update", couponId: COUPON_ID });
    expect(parseCouponRoute("POST", [COUPON_ID, "publish"])).toEqual({ kind: "publish", couponId: COUPON_ID });
    expect(parseCouponRoute("DELETE", [COUPON_ID])).toBeUndefined();
    expect(parseCouponRoute("GET", [COUPON_ID])).toBeUndefined();
  });

  it("validates input like promotion-service", () => {
    expect(validateCouponInput(INPUT).ok).toBe(true);
    expect(validateCouponInput({ ...INPUT, discountValue: 101 }).ok).toBe(false);
    expect(validateCouponInput({ ...INPUT, code: "bad code!" }).ok).toBe(false);
    expect(validateCouponInput({ ...INPUT, endsAt: INPUT.startsAt }).ok).toBe(false);
    expect(validateCouponInput({ ...INPUT, maxRedemptionsPerCustomer: 101 }).ok).toBe(false);
    expect(validateCouponInput({ ...INPUT, injected: true }).ok).toBe(false);
  });

  it("lists coupons through the gateway with a bounded projection", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ items: [ROW], limit: 25, offset: 0 }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleCoupons(request("?limit=25&offset=0"), []);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.items[0]).toMatchObject({ id: COUPON_ID, code: "HUE10", discountType: "PERCENTAGE", status: "DRAFT" });
    expect(body.items[0]).not.toHaveProperty("assigned_customer_id");
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toBe("https://gateway.test/api/v1/admin/coupons?limit=25&offset=0");
    expect((options.headers as Headers).get("Authorization")).toBe("Bearer staff-token");
  });

  it("rejects a scoped PROMOTION_VIEW grant and view-only mutations", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["PROMOTION_VIEW"],
      [{ permissionCode: "PROMOTION_VIEW", scopeType: "WAREHOUSE", scopeId: "WH-1" }]
    ));
    expect((await handleCoupons(request(), [])).status).toBe(403);

    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["PROMOTION_VIEW"],
      [{ permissionCode: "PROMOTION_VIEW", scopeType: "GLOBAL", scopeId: null }]
    ));
    const response = await handleCoupons(request("", { method: "POST", body: INPUT }), []);
    expect(response.status).toBe(403);
    expect((await response.json()).code).toBe("PERMISSION_DENIED");
  });

  it("creates a coupon with the snake_case backend payload", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json(ROW, { status: 201 }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleCoupons(request("", { method: "POST", body: INPUT }), []);
    expect(response.status).toBe(201);
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toBe("https://gateway.test/api/v1/admin/coupons");
    expect(JSON.parse(String(options.body))).toMatchObject({
      code: "HUE10", discount_type: "PERCENTAGE", discount_value: 10,
      max_discount_amount: 50000, minimum_order_amount: 200000
    });
  });

  it("rejects cross-origin mutations and pause without a reason", async () => {
    const crossOrigin = await handleCoupons(
      request(`/${COUPON_ID}/publish`, { method: "POST", origin: "https://evil.test" }),
      [COUPON_ID, "publish"]
    );
    expect(crossOrigin.status).toBe(403);

    const noReason = await handleCoupons(
      request(`/${COUPON_ID}/pause`, { method: "POST", body: { reason: "  " } }),
      [COUPON_ID, "pause"]
    );
    expect(noReason.status).toBe(400);
  });

  it("maps backend conflicts through with their code", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(
      { error: { code: "COUPON_CODE_EXISTS", message: "a coupon with this code already exists" } },
      { status: 409 }
    )));
    const response = await handleCoupons(request("", { method: "POST", body: INPUT }), []);
    expect(response.status).toBe(409);
    expect((await response.json()).code).toBe("COUPON_CODE_EXISTS");
  });
});
