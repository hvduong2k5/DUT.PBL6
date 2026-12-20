import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.mock("@/features/employee/auth/server", () => ({ requireEmployeeSession: vi.fn(), EmployeeAuthorizationError: class extends Error {} }));
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { handleAdminSupport } from "./handler";

const id = "5ec62d4a-0108-4da8-a562-a38debe807c5";
const fetchMock = vi.fn();
function mutation(origin = "http://localhost:3000", key = "repeatable-action-1234") {
  return new NextRequest(`http://localhost:3000/api/admin/support/tickets/${id}/claim`, { method: "POST", headers: { origin, "content-type": "application/json", "idempotency-key": key, cookie: "OMAMA_SESSION=5ec62d4a-0108-4da8-a562-a38debe807c5", "X-Internal-Token": "forged" }, body: JSON.stringify({ expected_version: 2, reason: "Handle support" }) });
}
describe("live Ticket BFF", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });
  beforeEach(() => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["TICKET_CLAIM", "TICKET_QUEUE_VIEW"] } as never);
  });
  it("rejects cross-site mutation before auth or upstream", async () => {
    expect((await handleAdminSupport(mutation("https://evil.test"), ["tickets", id, "claim"])).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("enforces action permission and idempotency", async () => {
    expect((await handleAdminSupport(mutation(undefined, ""), ["tickets", id, "claim"])).status).toBe(400);
    expect((await handleAdminSupport(mutation(undefined, ""), ["tickets", id, "release"])).status).toBe(400);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["TICKET_QUEUE_VIEW"] } as never);
    expect((await handleAdminSupport(mutation(), ["tickets", id, "claim"])).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("forwards only trusted session and preserves retry key", async () => {
    fetchMock.mockResolvedValue(Response.json({ data: { id } }));
    expect((await handleAdminSupport(mutation(), ["tickets", id, "claim"])).status).toBe(200);
    const [url, init] = fetchMock.mock.calls[0]; const headers = init.headers as Headers;
    expect(url).toBe(`http://identity.test/api/v1/admin/care-api/tickets/${id}/claim`);
    expect(headers.get("cookie")).toContain("OMAMA_SESSION="); expect(headers.get("authorization")).toBeNull(); expect(headers.get("x-internal-token")).toBeNull(); expect(headers.get("idempotency-key")).toBe("repeatable-action-1234"); expect(init.redirect).toBe("manual");
  });
  it("normalizes native Care errors and preserves Retry-After", async () => {
    fetchMock.mockResolvedValue(Response.json({ error: { code: "RATE_LIMITED", message: "Wait" } }, { status: 429, headers: { "Retry-After": "2" } }));
    const response = await handleAdminSupport(mutation(), ["tickets", id, "claim"]);
    expect(response.status).toBe(429); expect((await response.json()).code).toBe("RATE_LIMITED"); expect(response.headers.get("retry-after")).toBe("2");
  });
  it("fails closed on redirects and unavailable Care", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 302 })); expect((await handleAdminSupport(mutation(), ["tickets", id, "claim"])).status).toBe(502);
    fetchMock.mockRejectedValue(new Error("offline")); expect((await handleAdminSupport(mutation(), ["tickets", id, "claim"])).status).toBe(503);
  });
});
