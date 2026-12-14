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
});
