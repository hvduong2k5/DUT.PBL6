import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
const permissions = vi.hoisted(() => new Set<string>());
vi.mock("@/components/auth/employee-session-provider", () => ({ useEmployeeSession: () => ({ hasPermission: (value: string) => permissions.has(value) }) }));
import { InspectionRegistrationPanel, InspectionSnapshot } from "./inspection";
import { browserInspectionGuard, inspectionGuardKey, InspectionSession, type InspectionGuard } from "./inspection-session";
import { inspectionScope, parseInspectionReceipt, readInspectionJson } from "./inspection-model";

const id = "11111111-1111-4111-8111-111111111111";
const decision = "22222222-2222-4222-8222-222222222222";
const owner = "33333333-3333-4333-8333-333333333333";
const shipment = "44444444-4444-4444-8444-444444444444";
const record = { case_id: id, order_id: owner, reverse_shipment_id: shipment, status: "APPROVED", decision: { decision_id: decision, decision_version: 1, return_required: true, outcome: "APPROVED" } };
const scope = inspectionScope(record, id);
const receipt = { contract_version: "inventory-return-inspection-receipt.v1", request_id: owner, case_id: id, decision_id: decision, decision_version: 1, order_id: owner, reverse_shipment_id: shipment, scope_hash: "a".repeat(64), status: "REQUESTED", revision: 1, created_at: "2026-01-01T00:00:00Z" };
function fixture(shared?: { value: string | null }) {
  const marker = shared ?? { value: null as string | null }; let clock = Date.now(); let who = owner; let grants = ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"];
  let detail: unknown = record; let read: () => Promise<Response> = async () => Response.json({ code: "NOT_FOUND" }, { status: 404 });
  let post: () => Promise<Response> = async () => Response.json({ data: receipt }, { status: 201 });
  const posts: RequestInit[] = [];
  const guard: InspectionGuard = { blocked: () => marker.value !== null, matches: n => marker.value === n,
    reserve: async n => { if (marker.value !== null) throw new Error(); marker.value = n; },
    release: async (n, current) => { if (marker.value !== n || !current()) throw new Error(); marker.value = null; } };
  const fetcher = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    if (url === "/api/admin/session") return Response.json({ authenticated: true, employee: { employeeId: who }, permissions: grants });
    if (String(url).endsWith("/inspection-request")) { if (init?.method === "POST") { posts.push(init); return post(); } return read(); }
    if (url === `/api/admin/care-returns/cases/${id}`) return Response.json(detail);
    throw new Error("Unexpected network access");
  });
  const deps = { fetch: fetcher as typeof fetch, guard, uuid: () => crypto.randomUUID(), now: () => clock };
  const session = new InspectionSession(deps);
  return { session, deps, guard, marker, fetcher, posts, now: (v: number) => { clock = v; }, who: (v: string) => { who = v; }, grants: (v: string[]) => { grants = v; },
    detail: (v: unknown) => { detail = v; }, read: (v: () => Promise<Response>) => { read = v; }, post: (v: () => Promise<Response>) => { post = v; },
    ready: async () => { session.mount(); await session.lookup(id); expect(session.getSnapshot().phase).toBe("ready"); } };
}
afterEach(() => { vi.unstubAllGlobals(); permissions.clear(); });
describe("staff inspection registration", () => {
  it("stores only a non-sensitive nonce under a browser lock and refuses foreign clearing", async () => {
    const values = new Map<string, string>();
    vi.stubGlobal("isSecureContext", true); vi.stubGlobal("navigator", { locks: { request: async (_: string, _options: unknown, callback: (lock: object) => void) => callback({}) } });
    vi.stubGlobal("localStorage", { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => values.set(key, value), removeItem: (key: string) => values.delete(key) });
    const guard = browserInspectionGuard(); expect(guard.blocked()).toBe(false); await guard.reserve("nonce-only");
    expect([...values]).toEqual([[inspectionGuardKey, "nonce-only"]]); await expect(guard.reserve("other")).rejects.toThrow();
    await expect(guard.release("other", () => true)).rejects.toThrow(); await expect(guard.release("nonce-only", () => false)).rejects.toThrow();
    await guard.release("nonce-only", () => true); expect(values.size).toBe(0);
    vi.stubGlobal("isSecureContext", false); expect(() => guard.blocked()).toThrow(); await expect(guard.reserve("no")).rejects.toThrow();
  });
  it("renders view denial/read-only lookup without registration before a loaded scope", () => {
    expect(renderToStaticMarkup(<InspectionRegistrationPanel />)).toContain("Không đủ quyền");
    permissions.add("RETURN_CASE_VIEW"); const html = renderToStaticMarkup(<InspectionRegistrationPanel />);
    expect(html).toContain("Chỉ xem"); expect(html).toContain("Tra cứu / đối soát"); expect(html).not.toContain("Xác nhận đăng ký kiểm nhận");
    permissions.add("RETURN_CASE_REVIEW"); expect(renderToStaticMarkup(<InspectionRegistrationPanel />)).not.toContain("Xác nhận đăng ký kiểm nhận");
    const view = renderToStaticMarkup(<InspectionSnapshot value={parseInspectionReceipt({ data: receipt }, id)} />);
    expect(view).toContain("chưa xác nhận hàng đã về kho"); expect(view).toContain("Không xác nhận tồn bán được"); expect(view).not.toContain("<button");
  });
  it("accepts only closed case/decision/version/order/shipment-bound registrations", async () => {
    expect(parseInspectionReceipt({ data: receipt }, id, decision, scope)).toEqual(receipt);
    for (const created_at of ["2026-02-30T00:00:00Z", "2026-01-01T25:00:00Z", "0001-01-01T00:00:00Z"]) expect(() => parseInspectionReceipt({ data: { ...receipt, created_at } }, id)).toThrow();
    for (const data of [{ ...receipt, status: "RECEIVED" }, { ...receipt, revision: 2 }, { ...receipt, decision_version: 2147483648 }, { ...receipt, case_id: owner }, { ...receipt, order_id: id }, { ...receipt, reverse_shipment_id: id }, { ...receipt, decision_id: id }, { ...receipt, address: "private" }, { ...receipt, scope_hash: "A".repeat(64) }, { ...receipt, created_at: "invalid" }, { ...receipt, created_at: new Date(Date.now() + 600000).toISOString() }]) expect(() => parseInspectionReceipt({ data }, id, decision, scope)).toThrow();
    expect(() => parseInspectionReceipt({ data: null }, id)).toThrow();
    for (const raw of [JSON.stringify({ data: receipt }).replace('"revision":1', '"revision":1,"revision":1'), JSON.stringify({ data: receipt }) + "{}", "x".repeat(8193)]) await expect(readInspectionJson(new Response(raw, { headers: { "Content-Type": "application/json" } }))).rejects.toThrow();
  });
  it("prepares with reads only and refuses waived/unlinked/unapproved or stale records", async () => {
    for (const detail of [{ ...record, status: "CLOSED" }, { ...record, reverse_shipment_id: "" }, { ...record, decision: { ...record.decision, return_required: false } }, { ...record, decision: { ...record.decision, decision_version: 0 } }]) {
      const f = fixture(); f.detail(detail); f.session.mount(); await f.session.lookup(id); await f.session.submit(true); expect(f.posts).toHaveLength(0); expect(f.marker.value).toBeNull();
    }
    const f = fixture(); await f.ready(); expect(f.posts).toHaveLength(0); await f.session.submit(false); expect(f.marker.value).toBeNull();
    await f.session.lookup(id); f.now(Date.now() + 180001); await f.session.submit(true); expect(f.posts).toHaveLength(0);
  });
  it("does not register again if a receipt already exists or its lookup is uncertain", async () => {
    const f = fixture(); f.read(async () => Response.json({ data: receipt })); f.session.mount(); await f.session.lookup(id);
    expect(f.session.getSnapshot().phase).toBe("registered"); await f.session.submit(true); expect(f.posts).toHaveLength(0);
    const other = fixture(); other.read(async () => Response.json({ code: "PRIVATE" }, { status: 503 })); other.session.mount(); await other.session.lookup(id); await other.session.submit(true); expect(other.posts).toHaveLength(0);
  });
  it("freezes original bytes/key, serializes double clicks and replays unchanged after lost acknowledgement", async () => {
    const f = fixture(); await f.ready(); f.post(async () => { throw new Error("private provider message"); });
    await Promise.all([f.session.submit(true), f.session.submit(true)]); expect(f.posts).toHaveLength(1);
    const first = f.posts[0]; expect(first.body).toBe(JSON.stringify({ decision_id: decision })); expect(f.session.getSnapshot().phase).toBe("uncertain");
    expect(f.marker.value).not.toBe((first.headers as Record<string, string>)["Idempotency-Key"]); expect(f.session.getSnapshot().message).not.toContain("private provider");
    await f.session.lookup(owner); expect(f.posts).toHaveLength(1); expect(f.session.hasFrozen()).toBe(true);
    f.post(async () => Response.json({ data: receipt }, { status: 200 })); await f.session.submit();
    expect(f.posts).toHaveLength(2); expect(f.posts[1].body).toBe(first.body); expect(f.posts[1].headers).toEqual(first.headers);
    expect(f.session.getSnapshot().phase).toBe("registered"); expect(f.marker.value).toBeNull(); await f.session.submit(true); expect(f.posts).toHaveLength(2);
  });
  it("can reconcile the exact frozen scope by read without issuing another mutation", async () => {
    const f = fixture(); await f.ready(); f.post(async () => { throw new Error(); }); await f.session.submit(true);
    f.read(async () => Response.json({ data: receipt })); await f.session.lookup(owner);
    expect(f.session.getSnapshot().phase).toBe("registered"); expect(f.marker.value).toBeNull(); expect(f.posts).toHaveLength(1);
  });
  it("retains the original on malformed/mismatched responses, cooldown and conflicts", async () => {
    const f = fixture(); await f.ready(); f.post(async () => Response.json({ code: "PRIVATE" }, { status: 429, headers: { "Retry-After": "5" } }));
    await f.session.submit(true); await f.session.submit(); expect(f.posts).toHaveLength(1);
    f.now(Date.now() + 5001); f.post(async () => Response.json({ data: { ...receipt, decision_id: id } })); await f.session.submit();
    expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.marker.value).not.toBeNull();
    f.post(async () => Response.json({ code: "CONFLICT" }, { status: 409 })); await f.session.submit(); const count = f.posts.length;
    await f.session.lookup(id); await f.session.submit(); expect(f.posts).toHaveLength(count); expect(f.session.getSnapshot().retryAllowed).toBe(false);
  });
  it("blocks new keys across reload and competing tabs without persisting commands", async () => {
    const f = fixture(); await f.ready(); const other = new InspectionSession(f.deps); other.mount(); await other.lookup(id);
    f.post(async () => { throw new Error(); }); await Promise.all([f.session.submit(true), other.submit(true)]); expect(f.posts).toHaveLength(1);
    const nonce = f.marker.value; expect(nonce).toMatch(/^[a-f0-9-]{36}$/u); f.session.dispose();
    const reload = new InspectionSession(f.deps); reload.mount(); expect(reload.getSnapshot().phase).toBe("blocked");
    await reload.lookup(id); await reload.submit(true); expect(f.posts).toHaveLength(1); expect(f.marker.value).toBe(nonce);
  });
  it("denies changed employees or permissions before dispatch and cannot clear foreign markers", async () => {
    const f = fixture(); await f.ready(); f.who(id); await f.session.submit(true); expect(f.posts).toHaveLength(0);
    await f.session.lookup(id); f.grants(["RETURN_CASE_VIEW"]); await f.session.submit(true); expect(f.posts).toHaveLength(0);
    const g = fixture(); await g.ready(); g.post(async () => { throw new Error(); }); await g.session.submit(true);
    g.marker.value = "foreign-marker"; g.session.observeGuard(); expect(g.session.getSnapshot().phase).toBe("blocked");
    await g.session.submit(); expect(g.posts).toHaveLength(1); expect(g.marker.value).toBe("foreign-marker");
  });
  it("rechecks employee identity after lock reservation and after a successful network response", async () => {
    const f = fixture(); await f.ready(); f.guard.reserve = async n => { f.marker.value = n; f.who(id); };
    await f.session.submit(true); expect(f.posts).toHaveLength(0); expect(f.marker.value).not.toBeNull();
    const g = fixture(); await g.ready(); g.post(async () => { g.who(id); return Response.json({ data: receipt }, { status: 201 }); });
    await g.session.submit(true); expect(g.posts).toHaveLength(1); expect(g.session.getSnapshot().receipt).toBeUndefined(); expect(g.marker.value).not.toBeNull();
    g.who(owner); g.read(async () => Response.json({ data: receipt })); await g.session.lookup(id);
    expect(g.session.getSnapshot().phase).toBe("registered"); expect(g.marker.value).toBeNull();
  });
  it("does not dispatch after disposal during guard reservation or expose late replies after concealment", async () => {
    const f = fixture(); await f.ready(); let release!: () => void;
    f.guard.reserve = async n => { f.marker.value = n; await new Promise<void>(done => { release = done; }); };
    const sending = f.session.submit(true); await vi.waitFor(() => expect(release).toBeTypeOf("function")); f.session.dispose(); release(); await sending;
    expect(f.posts).toHaveLength(0); expect(f.marker.value).not.toBeNull();
    const g = fixture(); await g.ready(); let reply!: (response: Response) => void;
    g.post(() => new Promise(done => { reply = done; })); const waiting = g.session.submit(true);
    await vi.waitFor(() => expect(reply).toBeTypeOf("function")); g.session.conceal(); reply(Response.json({ data: receipt })); await waiting;
    expect(g.session.getSnapshot().receipt).toBeUndefined(); expect(g.marker.value).not.toBeNull();
  });
});
