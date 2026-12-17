import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { handleSupportRequest } from "./support-handler";

vi.mock("@/lib/auth/customer-auth", () => ({
  withCustomerAuth: async (_request: NextRequest, run: (credential: string | undefined) => Promise<Response>) => run(undefined),
}));

beforeEach(() => {
  vi.stubEnv("WEB_AUTH_MODE", "mock");
  vi.stubEnv("CUSTOMER_EXTENSIONS_UPSTREAM_URL", "https://support.fixture/api/v1");
});
afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });

describe("Support context failure handling", () => {
  it.each([
    () => new Response("<html>Sign in</html>", { headers: { "Content-Type": "text/html" } }),
    () => new Response("{broken", { headers: { "Content-Type": "application/json" } }),
    () => Response.json(null),
    () => Response.json([]),
    () => Response.json({}),
    () => new Response(null, { status: 302, headers: { Location: "https://login.fixture" } }),
  ])("rejects malformed or redirected context instead of opening an empty form", async fixture => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(fixture()));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(502);
    expect(await response.json()).toMatchObject({ code: "SUPPORT_RESPONSE_INVALID" });
  });

  it("preserves a valid context with empty configuration lists", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ customerMode: "REGISTERED", customer: null, subjects: [], priorities: [], linkableOrders: [], servicePromise: "", attachmentPolicy: {} })));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(200);
    expect(await response.json()).toMatchObject({ subjects: [], priorities: [], linkableOrders: [] });
  });

  it("rejects incomplete ticket details rather than inventing an empty ticket", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ messages: [] })));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/tickets/ticket-1"), ["tickets", "ticket-1"]);
    expect(response.status).toBe(502);
    expect(await response.json()).toMatchObject({ code: "SUPPORT_RESPONSE_INVALID" });
  });

  it("reports a missing context route as service unavailability", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ code: "NOT_FOUND" }, { status: 404 }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(503);
    expect(await response.json()).toMatchObject({ code: "SUPPORT_CONTEXT_UNAVAILABLE" });
    expect(fetcher.mock.calls[0][1].signal).toBeInstanceOf(AbortSignal);
  });

  it.each([401, 403])("preserves authentication and authorization failures with HTTP %s", async status => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ code: "ACCESS_FIXTURE" }, { status })));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(status);
  });

  it("preserves individual ticket not-found responses", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ code: "TICKET_NOT_FOUND" }, { status: 404 })));
    const id = "11111111-1111-4111-8111-111111111111";
    const response = await handleSupportRequest(new NextRequest(`https://store.fixture/api/support/tickets/${id}`), ["tickets", id]);
    expect(response.status).toBe(404);
    expect(await response.json()).toMatchObject({ code: "TICKET_NOT_FOUND" });
  });

  it("uses a customer-safe message when the upstream times out", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new DOMException("Fixture timeout", "TimeoutError")));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(503);
    const body = await response.json();
    expect(body.code).toBe("SUPPORT_UPSTREAM_UNAVAILABLE");
    expect(body.message).not.toMatch(/Mockoon|Gateway|timeout/iu);
  });

  it("keeps a transport failure while reading JSON retryable as 503", async () => {
    const body = new ReadableStream({ start(controller) { controller.error(new DOMException("Fixture body aborted", "AbortError")); } });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(body, { headers: { "Content-Type": "application/json" } })));
    const response = await handleSupportRequest(new NextRequest("https://store.fixture/api/support/context"), ["context"]);
    expect(response.status).toBe(503);
    expect(await response.json()).toMatchObject({ code: "SUPPORT_UPSTREAM_UNAVAILABLE" });
  });
});
