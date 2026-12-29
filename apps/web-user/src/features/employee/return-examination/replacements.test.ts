import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { GET, POST } from "@/app/api/admin/return-replacements/route";

vi.mock("@/features/employee/auth/server", () => ({ requireEmployeeSession: vi.fn(), EmployeeAuthorizationError: class extends Error {} }));
vi.mock("@/lib/auth/server-credential", () => ({ applyTrustedAuthorization: () => true }));
vi.mock("@/lib/auth/oidc-config", () => ({ publicWebOrigin: () => "https://shop.test" }));

const url = "https://shop.test/api/admin/return-replacements";
const command = { case_id: crypto.randomUUID(), action: "PACK" };
const key = crypto.randomUUID();
const request = (body: object, origin = "https://shop.test") => new NextRequest(url, {
  method: "POST", headers: { Origin: origin, "Content-Type": "application/json", "Idempotency-Key": key },
  body: JSON.stringify(body)
});
const relay = vi.fn();
beforeEach(() => {
  vi.stubEnv("CARE_QA_REPLACEMENTS_ENABLED", "true");
  vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://identity.test/api/v1");
  vi.stubGlobal("fetch", relay);
  vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_REPLACEMENT_ISSUE"] } as never);
});
afterEach(() => { vi.clearAllMocks(); vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

it("denies receiving-only staff, cross-origin requests and client-supplied quantities", async () => {
  expect((await POST(request(command, "https://elsewhere.test"))).status).toBe(403);
  expect((await POST(request({ ...command, quantity: 1 }))).status).toBe(400);
  expect((await POST(request({ ...command, action: "CONFIRM" }))).status).toBe(400);
  vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_GOODS_RECEIVE"] } as never);
  expect((await GET(new NextRequest(url))).status).toBe(403);
  expect(relay).not.toHaveBeenCalled();
});
it("forwards the original command key and rejects a mismatched receipt", async () => {
  relay.mockResolvedValueOnce(Response.json(command));
  expect((await POST(request(command))).status).toBe(200);
  const [target, init] = relay.mock.calls[0];
  expect(target).toBe(`https://identity.test/api/v1/admin/care-returns-api/cases/${command.case_id}/replacement`);
  expect(init.headers.get("Idempotency-Key")).toBe(key);
  expect(init.body).toBe(JSON.stringify({ action: "PACK" }));
  relay.mockResolvedValueOnce(Response.json({ ...command, case_id: crypto.randomUUID() }));
  expect((await POST(request(command))).status).toBe(503);
});
it("surfaces warehouse-not-configured instead of a generic failure", async () => {
  relay.mockResolvedValueOnce(Response.json({ code: "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED" }, { status: 503 }));
  const result = await GET(new NextRequest(url));
  expect(result.status).toBe(503);
  expect((await result.json()).code).toBe("REPLACEMENT_WAREHOUSE_NOT_CONFIGURED");
});
