import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { handleStaffCareReturns } from "./server";
import { parseRefund } from "./refund-model";
import { RefundSession } from "./refund-session";

vi.mock("@/features/employee/auth/server", async () => {
  const original = await vi.importActual<typeof import("@/features/employee/auth/server")>("@/features/employee/auth/server");
  return { ...original, requireEmployeeSession: vi.fn() };
});
const id = "11111111-1111-4111-8111-111111111111";
const owner = "22222222-2222-4222-8222-222222222222";
const fixture = (status = "PROCESSING") => ({ data: { case_id: id, decision_id: "33333333-3333-4333-8333-333333333333", status, amount_minor: 45000, currency: "VND",
  attempts: 1, history: [{ to: "PENDING_APPROVAL", created_at: "2026-01-01T00:00:00Z" }, { from: "PENDING_APPROVAL", to: "PROCESSING", created_at: "2026-01-01T00:00:05Z" }] } });
const path = ["cases", id, "refund"], url = `http://localhost:3000/api/admin/care-returns/${path.join("/")}`;
const fetcher = vi.fn();
const employee = { employee: { employeeId: owner }, permissions: ["RETURN_CASE_VIEW"] };
const req = (suffix = "") => new NextRequest(url + suffix, { headers: { Cookie: `OMAMA_SESSION=${owner}; private=secret`, Authorization: "Bearer forged" } });

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true"); vi.stubEnv("ADMIN_CARE_REFUND_READ_ENABLED", "true");
  vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
  vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
  vi.mocked(requireEmployeeSession).mockResolvedValue(employee as never);
  vi.stubGlobal("fetch", fetcher);
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

describe("refund Web boundary", () => {
  it("parses only a closed projection for this case", () => {
    expect(parseRefund(fixture(), id).status).toBe("PROCESSING");
    expect(() => parseRefund(fixture("UNKNOWN"), id)).toThrow();
    expect(() => parseRefund(fixture(), "66666666-6666-4666-8666-666666666666")).toThrow();
    const extra = fixture(); (extra.data as Record<string, unknown>).bank_account = "x";
    expect(() => parseRefund(extra, id)).toThrow();
  });
  it("is default off, rejects queries and never leaks upstream headers", async () => {
    vi.stubEnv("ADMIN_CARE_REFUND_READ_ENABLED", "false");
    expect((await handleStaffCareReturns(req(), path)).status).toBe(404);
    vi.stubEnv("ADMIN_CARE_REFUND_READ_ENABLED", "true");
    expect((await handleStaffCareReturns(req("?x=1"), path)).status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
    fetcher.mockImplementation(async () => Response.json(fixture(), { headers: { "Set-Cookie": "private" } }));
    const response = await handleStaffCareReturns(req(), path);
    expect(response.status).toBe(200); expect(await response.json()).toEqual(fixture());
    expect(response.headers.get("set-cookie")).toBeNull(); expect(response.headers.get("cache-control")).toBe("no-store");
    expect(fetcher.mock.calls[0][0]).toBe(`http://identity.test/api/v1/admin/care-returns-api/${path.join("/")}`);
  });
  it("rejects an invalid upstream payload", async () => {
    fetcher.mockImplementation(async () => Response.json(fixture("UNKNOWN")));
    expect((await handleStaffCareReturns(req(), path)).status).toBe(502);
  });
  it("session shows the value only after the session check passes", async () => {
    const calls: string[] = [];
    const session = new RefundSession(async (input) => {
      calls.push(String(input));
      return String(input).endsWith("/api/admin/session")
        ? Response.json({ authenticated: true, employee: { employeeId: owner }, permissions: ["RETURN_CASE_VIEW"] })
        : Response.json(fixture());
    }, owner);
    session.mount(); await session.lookup(id);
    expect(session.getSnapshot().phase).toBe("ready");
    expect(session.getSnapshot().value?.status).toBe("PROCESSING");
  });
});
