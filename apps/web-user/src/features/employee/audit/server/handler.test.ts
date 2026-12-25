import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { handleAudit } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn(),
}));

const WAREHOUSE_ID = "7d4c2f02-6a51-4a1f-9d54-2f2b7a0f9f10";
const TRUSTED_TOKEN = "trusted-access-token";
const HASH_ZERO = "0".repeat(64);
const HASH_A = "a".repeat(64);

const GLOBAL_SESSION = {
  permissions: ["AUDIT_VIEW"],
  permissionGrants: [{ permissionCode: "AUDIT_VIEW", scopeType: "GLOBAL", scopeId: null }],
  scopes: [{ resource: "AUDIT", level: "ALL" }],
} as unknown as EmployeeSession;

const ROW = {
  event_id: "00000000-0000-4000-8000-000000000001",
  spec_version: "1.0",
  event_type: "vn.omama.audit.record.v1",
  source: "https://omama.vn/services/order-service",
  subject: "entity:fulfillment:ORDER-1",
  occurred_at: "2026-12-01T10:00:00Z",
  received_at: "2026-12-01T10:00:01Z",
  traceparent: "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01",
  actor_id: "staff:1",
  actor_role: "SALES",
  ip_address: "127.0.0.1",
  action: "AssignTask",
  outcome: "SUCCESS",
  entity_type: "FULFILLMENT_ORDER",
  entity_id: "ORDER-1",
  before_state: {},
  after_state: { state: "READY" },
  change_reason: "demo",
  request_id: "req-1",
  sequence: 1,
  prev_entity_hash: HASH_ZERO,
  current_entity_hash: HASH_A,
  raw_event: { secret: "must never pass through" },
  injected: "must never pass through"
};

function request(path = "", query = "", init: { method?: string; headers?: Record<string, string> } = {}) {
  return new NextRequest(`https://store.test/api/admin/audit${path}${query}`, {
    method: init.method ?? "GET",
    headers: { Cookie: `oma_access_token=${TRUSTED_TOKEN}`, ...init.headers }
  });
}

function mockSession(session: EmployeeSession = GLOBAL_SESSION) {
  vi.mocked(requireEmployeeSession).mockResolvedValue(session);
}

describe("Audit BFF handler", () => {
  beforeEach(() => {
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://audit.test/api/v1");
    mockSession();
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("returns 401 when the employee is not logged in", async () => {
    vi.mocked(requireEmployeeSession).mockRejectedValue(new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "Vui lòng đăng nhập."));
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(401);
    expect((await response.json()).code).toBe("AUTH_REQUIRED");
  });

  it("returns 403 when the session has no AUDIT_VIEW grant", async () => {
    mockSession({ permissions: [], scopes: [] } as unknown as EmployeeSession);
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(403);
  });

  it("returns 403 for a WAREHOUSE-scoped AUDIT_VIEW grant", async () => {
    mockSession({
      permissions: ["AUDIT_VIEW"],
      permissionGrants: [{ permissionCode: "AUDIT_VIEW", scopeType: "WAREHOUSE", scopeId: WAREHOUSE_ID }],
      scopes: [{ resource: "AUDIT", level: "ASSIGNED_ONLY" }]
    } as unknown as EmployeeSession);
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(403);
    expect((await response.json()).code).toBe("PERMISSION_DENIED");
  });

  it("lists entries with a bounded projection and ignores spoofed client headers", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json([ROW]));
    vi.stubGlobal("fetch", fetcher);

    const response = await handleAudit(request("", "?actor=staff%3A1&outcome=SUCCESS&limit=10", {
      headers: {
        Authorization: "Bearer attacker-supplied",
        "X-User-Id": "attacker",
        "X-Employee-Permissions": "AUDIT_VIEW"
      }
    }), []);

    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.items).toHaveLength(1);
    expect(body.items[0]).toMatchObject({ eventId: ROW.event_id, actorId: "staff:1", outcome: "SUCCESS" });
    expect(body.items[0]).not.toHaveProperty("raw_event");
    expect(body.items[0]).not.toHaveProperty("injected");
    expect(body).toMatchObject({ limit: 10, offset: 0, hasMore: false });

    const [url, options] = fetcher.mock.calls[0] as [string, RequestInit];
    expect(url).toContain("https://audit.test/api/v1/audit/audit_entries?");
    expect(url).toContain("actor_id=eq.staff%3A1");
    expect(url).toContain("outcome=eq.SUCCESS");
    expect(url).toContain("limit=11");
    expect((options.headers as Headers).get("Authorization")).toBe(`Bearer ${TRUSTED_TOKEN}`);
    expect((options.headers as Headers).get("X-User-Id")).toBeNull();
    expect((options.headers as Headers).get("X-Employee-Permissions")).toBeNull();
  });

  it("returns 503 AUDIT_AUTH_UNAVAILABLE when no oma_access_token cookie is available", async () => {
    const response = await handleAudit(new NextRequest("https://store.test/api/admin/audit", { headers: { Cookie: "OMAMA_SESSION=opaque-session" } }), []);
    expect(response.status).toBe(503);
    expect((await response.json()).code).toBe("AUDIT_AUTH_UNAVAILABLE");
  });


  it("does not report a missing pg_role claim as an expired login", async () => {
    const payload = Buffer.from(JSON.stringify({ sub: "staff-1" })).toString("base64url");
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAudit(new NextRequest("https://store.test/api/admin/audit", {
      headers: { Cookie: `oma_access_token=header.${payload}.signature` }
    }), []);
    expect(response.status).toBe(503);
    expect((await response.json()).code).toBe("AUDIT_PG_ROLE_MISSING");
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("maps an upstream 401 to a configuration error, not a re-login loop", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 401 })));
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(503);
    expect((await response.json()).code).toBe("AUDIT_PG_ROLE_MISSING");
  });

  it("returns 503 when the audit read API is unreachable", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("connection refused")));
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(503);
    expect((await response.json()).code).toBe("AUDIT_UPSTREAM_UNAVAILABLE");
  });

  it("returns 502 when the upstream payload is malformed", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json([{ ...ROW, actor_id: 42 }])));
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(502);
    expect((await response.json()).code).toBe("AUDIT_INVALID_RESPONSE");
  });

  it("returns 502 when the upstream body is not JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("not-json", { status: 200, headers: { "Content-Type": "application/json" } })));
    const response = await handleAudit(request(), []);
    expect(response.status).toBe(502);
  });

  it("rejects unsupported query parameters and duplicate values with 400", async () => {
    expect((await handleAudit(request("", "?select=*"), [])).status).toBe(400);
    expect((await handleAudit(request("", "?limit=0"), [])).status).toBe(400);
    expect((await handleAudit(request("", "?limit=5&limit=6"), [])).status).toBe(400);
    expect((await handleAudit(request("", "?from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z"), [])).status).toBe(400);
  });

  it("rejects unknown paths and non-GET methods with 404", async () => {
    expect((await handleAudit(request("/events"), ["events"])).status).toBe(404);
    expect((await handleAudit(request("", "", { method: "POST" }), [])).status).toBe(404);
  });

  it("returns a detail projection or 404 when the event does not exist", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json([ROW]));
    vi.stubGlobal("fetch", fetcher);
    const found = await handleAudit(request(`/events/${ROW.event_id}`), ["events", ROW.event_id]);
    expect(found.status).toBe(200);
    expect((await found.json()).item).toMatchObject({ eventId: ROW.event_id, beforeState: {}, afterState: { state: "READY" }, prevEntityHash: HASH_ZERO });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json([])));
    const missing = await handleAudit(request(`/events/${ROW.event_id}`), ["events", ROW.event_id]);
    expect(missing.status).toBe(404);
    expect((await missing.json()).code).toBe("AUDIT_EVENT_NOT_FOUND");
  });

  it("returns entity history in sequence order and a validated integrity verdict", async () => {
    const fetcher = vi.fn()
      .mockResolvedValueOnce(Response.json([ROW]))
      .mockResolvedValueOnce(Response.json({ ok: true }));
    vi.stubGlobal("fetch", fetcher);

    const history = await handleAudit(request("/entities/FULFILLMENT_ORDER/ORDER-1"), ["entities", "FULFILLMENT_ORDER", "ORDER-1"]);
    expect(history.status).toBe(200);
    expect((await history.json()).items).toHaveLength(1);
    expect(fetcher.mock.calls[0][0]).toContain("order=sequence.asc");
    expect(fetcher.mock.calls[0][0]).toContain("entity_type=eq.FULFILLMENT_ORDER");

    const integrity = await handleAudit(request("/integrity?entityType=FULFILLMENT_ORDER&entityId=ORDER-1"), ["integrity"]);
    expect(integrity.status).toBe(200);
    expect(await integrity.json()).toEqual({ ok: true });
    expect(fetcher.mock.calls[1][0]).toContain("/rpc/integrity?");
    expect(fetcher.mock.calls[1][0]).toContain("p_entity_type=FULFILLMENT_ORDER");
  });

  it("returns a broken integrity verdict without inventing fields", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ ok: false, brokenAtSequence: 2, expectedPrevHash: HASH_A, actualPrevHash: HASH_ZERO, extra: "drop" })));
    const response = await handleAudit(request("/integrity?entityType=FULFILLMENT_ORDER&entityId=ORDER-1"), ["integrity"]);
    expect(response.status).toBe(200);
    expect(await response.json()).toEqual({ ok: false, brokenAtSequence: 2, expectedPrevHash: HASH_A, actualPrevHash: HASH_ZERO });
  });

  it("requires entityType and entityId for integrity checks", async () => {
    const response = await handleAudit(request("/integrity"), ["integrity"]);
    expect(response.status).toBe(400);
  });
});
