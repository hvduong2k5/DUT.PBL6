import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { GatewayAdminError, gatewayAdminFetch } from "./gateway-admin";

const SESSION = "11111111-1111-4111-8111-111111111111";
const COUPON_ID = "00000000-0000-4000-8000-000000000001";
const CUSTOMER_ID = "00000000-0000-4000-8000-000000000002";

function bffRequest(cookie = `OMAMA_SESSION=${SESSION}; private=do-not-forward`) {
  return new NextRequest("http://localhost:3000/api/admin/coupons", {
    headers: { Cookie: cookie, Authorization: "Bearer forged", Origin: "http://localhost:3000" }
  });
}

describe("gatewayAdminFetch identity-BFF relay", () => {
  beforeEach(() => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000");
    vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("relays coupon reads through identity promotion-api with the session cookie and Origin", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ items: [], limit: 25, offset: 0 }));
    vi.stubGlobal("fetch", fetcher);
    const { status, payload } = await gatewayAdminFetch(bffRequest(), "/admin/coupons?limit=25&offset=0");
    expect(status).toBe(200);
    expect(payload).toMatchObject({ items: [] });
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toBe("http://identity.test/api/v1/admin/promotion-api/coupons?limit=25&offset=0");
    const headers = options.headers as Headers;
    expect(headers.get("Cookie")).toBe(`OMAMA_SESSION=${SESSION}`);
    expect(headers.get("Origin")).toBe("http://localhost:3000");
    expect(headers.get("Authorization")).toBeNull();
  });

  it("relays coupon mutations with their JSON body", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ id: COUPON_ID }, { status: 201 }));
    vi.stubGlobal("fetch", fetcher);
    const { status } = await gatewayAdminFetch(bffRequest(), "/admin/coupons", { method: "POST", body: { code: "HUE10" } });
    expect(status).toBe(201);
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toBe("http://identity.test/api/v1/admin/promotion-api/coupons");
    expect(options.method).toBe("POST");
    expect(JSON.parse(String(options.body))).toEqual({ code: "HUE10" });
    expect((options.headers as Headers).get("Content-Type")).toBe("application/json");

    fetcher.mockResolvedValue(Response.json({ id: COUPON_ID }));
    await gatewayAdminFetch(bffRequest(), `/admin/coupons/${COUPON_ID}/publish`, { method: "POST" });
    expect((fetcher.mock.calls[1][0] as URL).toString())
      .toBe(`http://identity.test/api/v1/admin/promotion-api/coupons/${COUPON_ID}/publish`);
  });

  it("relays customer reads through identity profile-api", async () => {
    const fetcher = vi.fn().mockImplementation(async () => Response.json({ items: [], total: 0 }));
    vi.stubGlobal("fetch", fetcher);
    await gatewayAdminFetch(bffRequest(), "/admin/customers?q=Nguyen&limit=25&offset=0");
    await gatewayAdminFetch(bffRequest(), `/admin/customers/${CUSTOMER_ID}`);
    expect((fetcher.mock.calls[0][0] as URL).toString())
      .toBe("http://identity.test/api/v1/admin/profile-api/customers?q=Nguyen&limit=25&offset=0");
    expect((fetcher.mock.calls[1][0] as URL).toString())
      .toBe(`http://identity.test/api/v1/admin/profile-api/customers/${CUSTOMER_ID}`);
    for (const [, options] of fetcher.mock.calls as Array<[URL, RequestInit]>) {
      expect((options.headers as Headers).get("Cookie")).toBe(`OMAMA_SESSION=${SESSION}`);
      expect((options.headers as Headers).get("Authorization")).toBeNull();
    }
  });

  it("keeps a clear 503 for staff routes without an identity relay", async () => {
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    for (const path of ["/admin/orders", "/admin/couponsXYZ", "/admin/customers-export", "/admin/promotion-api/coupons"]) {
      await expect(gatewayAdminFetch(bffRequest(), path)).rejects.toMatchObject({
        status: 503, code: "STAFF_JWT_REQUIRED"
      } satisfies Partial<GatewayAdminError>);
    }
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("fails clearly when the session cookie is missing", async () => {
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    await expect(gatewayAdminFetch(bffRequest("private=only"), "/admin/coupons"))
      .rejects.toMatchObject({ status: 503, code: "STAFF_TOKEN_UNAVAILABLE" });
    expect(fetcher).not.toHaveBeenCalled();
  });
});

describe("gatewayAdminFetch OIDC mode", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("keeps calling the gateway with the staff bearer token", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1");
    const fetcher = vi.fn().mockResolvedValue(Response.json({ items: [] }));
    vi.stubGlobal("fetch", fetcher);
    const request = new NextRequest("https://store.test/api/admin/coupons", {
      headers: { Cookie: "oma_access_token=staff-jwt" }
    });
    await gatewayAdminFetch(request, "/admin/coupons?limit=25&offset=0");
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toBe("https://gateway.test/api/v1/admin/coupons?limit=25&offset=0");
    expect((options.headers as Headers).get("Authorization")).toBe("Bearer staff-jwt");
    expect((options.headers as Headers).get("Cookie")).toBeNull();
  });

  it("retries a read once when the upstream fetch fails transiently", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1");
    const fetcher = vi.fn()
      .mockRejectedValueOnce(new TypeError("fetch failed"))
      .mockResolvedValueOnce(Response.json({ items: [], total: 0 }));
    vi.stubGlobal("fetch", fetcher);
    const request = new NextRequest("https://store.test/api/admin/customers", {
      headers: { Cookie: "oma_access_token=staff-token" }
    });
    const { status } = await gatewayAdminFetch(request, "/admin/customers?limit=50&offset=0");
    expect(status).toBe(200);
    expect(fetcher).toHaveBeenCalledTimes(2);
  });

  it("does not replay a mutation when the upstream fetch fails", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1");
    const fetcher = vi.fn().mockRejectedValue(new TypeError("fetch failed"));
    vi.stubGlobal("fetch", fetcher);
    const request = new NextRequest("https://store.test/api/admin/coupons", {
      headers: { Cookie: "oma_access_token=staff-token" }
    });
    await expect(gatewayAdminFetch(request, "/admin/coupons", { method: "POST", body: { code: "HUE10" } }))
      .rejects.toMatchObject({ status: 503, code: "UPSTREAM_UNAVAILABLE" });
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
});
