import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
const auth = vi.hoisted(() => ({ credential: "5ec62d4a-0108-4da8-a562-a38debe807c5" as string | undefined }));
vi.mock("@/lib/auth/customer-auth", () => ({ withCustomerAuth: (_: unknown, next: (credential?: string) => unknown) => next(auth.credential) }));
import { handleCareReturns } from "./handler";
const id = "5ec62d4a-0108-4da8-a562-a38debe807c5";
const fetcher = vi.fn();
function post(body: object = { message: "Proof", expected_revision: 2 }, origin = "http://localhost:3000") {
  return new NextRequest(`http://localhost:3000/api/care-returns/returns/${id}/supplements`, { method: "POST", headers: { origin, "content-type": "application/json", "idempotency-key": "stable-return-key-12345", "x-user-id": "forged", "x-internal-token": "forged" }, body: JSON.stringify(body) });
}
describe("native Care Return relay", () => {
  beforeEach(() => { vi.stubEnv("CARE_RETURNS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1"); fetcher.mockReset(); vi.stubGlobal("fetch", fetcher); });
  afterEach(() => { auth.credential = id; vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("defaults closed and rejects creation, staff routes, forged queries and cross-site writes", async () => {
    vi.stubEnv("CARE_RETURNS_ENABLED", "false"); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(404);
    vi.stubEnv("CARE_RETURNS_ENABLED", "true");
    expect((await handleCareReturns(post(), ["returns"])).status).toBe(404);
    expect((await handleCareReturns(post(), ["admin", "returns"])).status).toBe(404);
    expect((await handleCareReturns(post(undefined, "https://evil.test"), ["returns", id, "supplements"])).status).toBe(403);
    for (const query of ["customer_id=forged", "page=1&page=2", "pageSize=101", "status=REFUNDED"]) expect((await handleCareReturns(new NextRequest(`http://localhost:3000/api/care-returns/returns?${query}`), ["returns"])).status).toBe(400);
    expect((await handleCareReturns(post({ purpose: "TICKET_ATTACHMENT" }), ["media", "upload-sessions"])).status).toBe(400);
    expect((await handleCareReturns(post({ expected_revision: 2, approved_amount_minor: 1 }), ["returns", id, "supplements"])).status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards session credentials and stable keys but no browser identity headers", async () => {
    fetcher.mockResolvedValue(Response.json({ messageId: id, message: "Proof", fileIds: [], occurredAt: "2026-11-30T00:00:00Z" }, { status: 201 }));
    const response = await handleCareReturns(post(), ["returns", id, "supplements"]);
    expect(response.status).toBe(201); const [url, init] = fetcher.mock.calls[0];
    expect(url).toBe(`http://identity.test/api/v1/care-returns-api/returns/${id}/supplements`);
    expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${id}`); expect(init.headers.get("origin")).toBe("http://localhost:3000");
    expect(init.headers.get("x-user-id")).toBeNull(); expect(init.headers.get("x-internal-token")).toBeNull();
    expect(init.headers.get("idempotency-key")).toBe("stable-return-key-12345"); expect(init.redirect).toBe("manual");
    expect(response.headers.get("cache-control")).toBe("no-store");
  });
  it("preserves replay/conflict/ownership statuses and bounds invalid responses", async () => {
    for (const status of [200, 404, 409, 429]) {
      fetcher.mockResolvedValue(Response.json({ code: "RESULT" }, { status, headers: { "retry-after": "4" } }));
      const response = await handleCareReturns(post(), ["returns", id, "supplements"]);
      expect(response.status).toBe(status); expect(response.headers.get("retry-after")).toBe("4");
    }
    for (const response of [new Response(null, { status: 307 }), Response.json(["invalid"]), Response.json({ large: "x".repeat(1048577) })]) {
      fetcher.mockResolvedValue(response); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(502);
    }
    fetcher.mockRejectedValue(new Error("offline")); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(503);
  });
  it("supports OIDC credentials without forwarding browser cookies", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    fetcher.mockResolvedValue(Response.json({ items: [], total: 0, page: 1, pageSize: 20 }));
    const response = await handleCareReturns(new NextRequest("http://localhost:3000/api/care-returns/returns"), ["returns"]);
    expect(response.status).toBe(200);
    const headers = fetcher.mock.calls[0][1].headers as Headers;
    expect(headers.get("authorization")).toBe(`Bearer ${id}`); expect(headers.get("cookie")).toBeNull();
  });
  it("rejects missing sessions and oversized mutation bodies before forwarding", async () => {
    auth.credential = undefined;
    expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(401);
    auth.credential = id;
    expect((await handleCareReturns(post({ message: "x".repeat(65537), expected_revision: 2 }), ["returns", id, "supplements"])).status).toBe(413);
    expect(fetcher).not.toHaveBeenCalled();
  });
});
