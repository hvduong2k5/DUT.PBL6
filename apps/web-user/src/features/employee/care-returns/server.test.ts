import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.mock("@/features/employee/auth/server", () => ({requireEmployeeSession: vi.fn(), EmployeeAuthorizationError: class extends Error { constructor(readonly status: number, readonly code: string) { super(code); } }}));
import { requireEmployeeSession, EmployeeAuthorizationError } from "@/features/employee/auth/server";
import { handleStaffCareReturns } from "./server";
import { returnFixture } from "./fixture";
const id = returnFixture.case_id;
const fetchMock = vi.fn();
function request(body?: unknown, origin = "http://localhost:3000", key = "care-return-review-0001") {
  return new NextRequest(`http://localhost:3000/api/admin/care-returns/cases${body ? `/${id}/actions` : ""}`, {method: body ? "POST" : "GET", headers: {origin, "content-type": "application/json", "idempotency-key": key, cookie: "OMAMA_SESSION=11111111-1111-4111-8111-111111111111; private=do-not-forward", Authorization: "Bearer forged", "X-User-Id": "forged", "X-Internal-Token": "forged"}, ...(body ? {body: JSON.stringify(body)} : {})});
}
const review = {action: "START_REVIEW", expected_revision: 1, note: "Review evidence"};
const paths = ["cases", id, "actions"];
describe("native staff Return BFF", () => {
  const intakePath = ["intakes", id, "cancellation"];
  const intakeSnapshot = { data: { case_id: id, status: "PENDING", revision: 1, attempts: 0, next_attempt_at: "2026-12-03T00:00:00Z" } };
  it("gates intake separately and requires exact route, origin and review permission", async () => {
    expect((await handleStaffCareReturns(request(), intakePath)).status).toBe(404);
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    expect((await handleStaffCareReturns(request({ reason: "Checked" }, "https://evil.test"), intakePath)).status).toBe(403);
    expect((await handleStaffCareReturns(request(), [...intakePath, "retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW"] } as never);
    expect((await handleStaffCareReturns(request({ reason: "Checked" }), intakePath)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("relays intake retry with the exact body/key and only trusted session headers", async () => {
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    const body = { reason: "Provider fixed", expected_revision: 3 };
    fetchMock.mockResolvedValue(Response.json(intakeSnapshot, { status: 202, headers: { "Set-Cookie": "private" } }));
    const response = await handleStaffCareReturns(request(body), [...intakePath, "retry"]);
    expect(response.status).toBe(202); expect(await response.json()).toEqual(intakeSnapshot);
    expect(response.headers.get("set-cookie")).toBeNull(); expect(response.headers.get("cache-control")).toBe("no-store");
    const [url, init] = fetchMock.mock.calls[0]; expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/intakes/${id}/cancellation/retry`);
    expect(init.body).toBe(JSON.stringify(body)); expect(init.headers.get("idempotency-key")).toBe("care-return-review-0001");
    expect(init.headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111");
    for (const name of ["authorization", "x-internal-token", "x-user-id"]) expect(init.headers.get(name)).toBeNull();
    expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
  });
  it("rejects intake command overrides, wrong receipts and dependency uncertainty", async () => {
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    for (const body of [{ reason: "Checked", order_id: id }, { reason: " " }, { reason: "Checked", expected_revision: 1 }]) expect((await handleStaffCareReturns(request(body), intakePath)).status).toBe(400);
    expect((await handleStaffCareReturns(request({ reason: "Fixed" }), [...intakePath, "retry"])).status).toBe(400); expect(fetchMock).not.toHaveBeenCalled();
    for (const payload of [{ ...intakeSnapshot, reason: "private" }, { data: { ...intakeSnapshot.data, reason: "private" } }, { data: { ...intakeSnapshot.data, case_id: "wrong" } }, { data: { ...intakeSnapshot.data, status: "CONFIRMED" } }]) {
      fetchMock.mockResolvedValue(Response.json(payload)); const response = await handleStaffCareReturns(request(), intakePath);
      expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    fetchMock.mockResolvedValue(Response.json(intakeSnapshot, { status: 200 })); expect((await handleStaffCareReturns(request({ reason: "Checked" }), intakePath)).status).toBe(502);
    for (const status of [401, 403, 404, 409, 429, 503]) {
      fetchMock.mockResolvedValue(Response.json({ code: "CARE_UPSTREAM_ERROR", message: "private" }, { status, headers: { "Retry-After": "2" } }));
      const response = await handleStaffCareReturns(request(), intakePath); expect(response.status).toBe(status); expect(response.headers.get("retry-after")).toBe("2"); expect(await response.text()).not.toContain("private");
    }
  });
  it("relays exact read-only shipment routes with trusted credentials and no query overrides", async () => {
    const path = ["cases", id, "reverse-shipment"];
    const snapshot = { data: { return_shipment_id: id, status: "CREATED", revision: 2 } };
    fetchMock.mockResolvedValue(Response.json(snapshot, { headers: { "Set-Cookie": "private" } }));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(200); expect(await response.json()).toEqual(snapshot);
    expect(response.headers.get("cache-control")).toBe("no-store"); expect(response.headers.get("set-cookie")).toBeNull();
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/reverse-shipment`);
    expect(init.method).toBe("GET"); expect(init.body).toBeUndefined(); expect(init.redirect).toBe("manual");
    expect(init.headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111");
    for (const name of ["authorization", "x-user-id", "x-internal-token", "idempotency-key"]) expect(init.headers.get(name)).toBeNull();
    fetchMock.mockClear();
    expect((await handleStaffCareReturns(new NextRequest(`http://localhost/api/admin/care-returns/cases/${id}/reverse-shipment?shipment_id=${id}`), path)).status).toBe(400);
    expect((await handleStaffCareReturns(request(review), path)).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_DECIDE"] } as never);
    expect((await handleStaffCareReturns(request(), path)).status).toBe(403);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("does not relay private or malformed shipment data and preserves dependency failure", async () => {
    const path = ["cases", id, "reverse-shipment"];
    const valid = { data: { return_shipment_id: id, status: "CREATED", revision: 1 } };
    for (const payload of [{ data: null }, valid]) {
      fetchMock.mockResolvedValue(Response.json(payload));
      const response = await handleStaffCareReturns(request(), path);
      expect(response.status).toBe(200); expect(await response.json()).toEqual(payload);
    }
    for (const payload of [{}, { ...valid, phone: "private" }, { data: { ...valid.data, address: "private" } }, { data: { ...valid.data, status: "DELIVERED" } }, { data: { ...valid.data, revision: Number.MAX_SAFE_INTEGER + 1 } }]) {
      fetchMock.mockResolvedValue(Response.json(payload));
      const response = await handleStaffCareReturns(request(), path);
      expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    fetchMock.mockResolvedValue(Response.json(valid, { status: 201 }));
    expect((await handleStaffCareReturns(request(), path)).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json({ code: "DEPENDENCY_UNAVAILABLE", message: "private" }, { status: 503 }));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(503); expect(await response.text()).not.toContain("private");
  });
  it("requires separate evidence permission and forwards only the case/file route", async () => {
    const path = ["cases", id, "evidence", returnFixture.lines[0].case_line_id, "access"];
    expect((await handleStaffCareReturns(request(), path)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_EVIDENCE_VIEW"]} as never);
    fetchMock.mockResolvedValue(Response.json({data: {file_id: path[3], access_url: "https://storage.test/private"}}));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(200); expect(response.headers.get("cache-control")).toBe("no-store");
    expect(fetchMock.mock.calls[0][0]).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/evidence/${path[3]}/access`);
    const withOwner = new NextRequest(`http://localhost/api/admin/care-returns/cases/${id}/evidence/${path[3]}/access?owner_id=forged`);
    expect((await handleStaffCareReturns(withOwner, path)).status).toBe(400);
  });
  beforeEach(() => {
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); vi.mocked(requireEmployeeSession).mockReset();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW", "RETURN_CASE_DECIDE"]} as never);
  });
  afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("defaults off independently and rejects unknown routes", async () => {
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "false"); expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(404); expect(requireEmployeeSession).not.toHaveBeenCalled();
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true");
    for (const path of [["refunds"], ["cases", id, "files"], ["cases", ".."], ["cases", id, "../refund"]]) expect((await handleStaffCareReturns(request(), path)).status).toBe(404);
    expect((await handleStaffCareReturns(request(review), ["cases"])).status).toBe(404); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("rejects cross-origin requests, duplicate queries and spoofed filters", async () => {
    expect((await handleStaffCareReturns(request(review, "https://evil.test"), paths)).status).toBe(403);
    for (const query of ["page=1&page=2", "pageSize=101", "status=REFUNDED", "customer_id=forged"]) {
      expect((await handleStaffCareReturns(new NextRequest(`http://localhost/api/admin/care-returns/cases?${query}`), ["cases"])).status).toBe(400);
    }
    expect(requireEmployeeSession).not.toHaveBeenCalled(); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("requires view, action and separate positive-waiver permissions", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW"]} as never);
    expect((await handleStaffCareReturns(request(review), paths)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_DECIDE"]} as never);
    const decision = {action: "DECIDE", expected_revision: 2, note: "Reviewed", reason_code: "DAMAGED", return_required: false, lines: [{return_case_line_id: returnFixture.lines[0].case_line_id, approved_quantity: 1, approved_amount_minor: 100}]};
    expect((await handleStaffCareReturns(request(decision), paths)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_DECIDE", "RETURN_CASE_REFUND_WITHOUT_RETURN"]} as never);
    fetchMock.mockResolvedValue(Response.json(returnFixture));
    expect((await handleStaffCareReturns(request(decision), paths)).status).toBe(200);
  });
  it("forwards only trusted credentials, exact body and retry key", async () => {
    fetchMock.mockResolvedValue(Response.json(returnFixture, {headers: {"Set-Cookie": "private"}}));
    const response = await handleStaffCareReturns(request(review), paths);
    expect(response.status).toBe(200); expect(response.headers.get("cache-control")).toBe("no-store"); expect(response.headers.get("set-cookie")).toBeNull();
    const [url, init] = fetchMock.mock.calls[0]; const headers = init.headers as Headers;
    expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/actions`);
    expect(headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111"); expect(headers.get("origin")).toBe("http://localhost:3000");
    for (const name of ["authorization", "x-user-id", "x-internal-token"]) expect(headers.get(name)).toBeNull();
    expect(headers.get("idempotency-key")).toBe("care-return-review-0001"); expect(init.body).toBe(JSON.stringify(review)); expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
  });
  it("supports the existing OIDC access-token cookie without trusting browser bearer", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc"); fetchMock.mockResolvedValue(Response.json({items: [], total: 0}));
    const req = new NextRequest("http://localhost:3000/api/admin/care-returns/cases", {headers: {cookie: "oma_access_token=trusted-token", Authorization: "Bearer forged"}});
    expect((await handleStaffCareReturns(req, ["cases"])).status).toBe(200);
    expect(fetchMock.mock.calls[0][1].headers.get("authorization")).toBe("Bearer trusted-token"); expect(fetchMock.mock.calls[0][1].headers.get("cookie")).toBeNull();
  });
  it("requires keys, valid bounded JSON and exact fields", async () => {
    expect((await handleStaffCareReturns(request(review, undefined, ""), paths)).status).toBe(400);
    expect((await handleStaffCareReturns(request({...review, actor_id: "forged"}), paths)).status).toBe(400);
    expect((await handleStaffCareReturns(request({...review, note: "x".repeat(70000)}), paths)).status).toBe(413); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("redacts upstream errors and preserves Retry-After for identical retries", async () => {
    fetchMock.mockResolvedValue(Response.json({code: "REVISION_CONFLICT", message: "private database info"}, {status: 409, headers: {"Retry-After": "2"}}));
    const response = await handleStaffCareReturns(request(review), paths);
    expect(response.status).toBe(409); expect(response.headers.get("retry-after")).toBe("2"); expect(await response.text()).not.toContain("private database info");
  });
  it("fails closed on redirects, non-JSON, oversized replies and authentication errors", async () => {
    for (const reply of [new Response(null, {status: 302}), new Response("<html>private</html>"), new Response("x".repeat((1 << 20) + 1), {headers: {"Content-Type": "application/json"}})]) { fetchMock.mockResolvedValue(reply); expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(502); }
    vi.mocked(requireEmployeeSession).mockRejectedValue(new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "Expired"));
    expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(401);
  });
});
