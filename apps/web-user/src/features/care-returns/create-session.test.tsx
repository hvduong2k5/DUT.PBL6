import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ReturnCreateSession, browserIntakeGuard, intakeGuardKey, type IntakeGuard } from "./create-session";
import { CustomerReturnCreate } from "./create";

const order = "11111111-1111-4111-8111-111111111111";
const owner = "22222222-2222-4222-8222-222222222222";
const caseId = "33333333-3333-4333-8333-333333333333";
const start = Date.parse("2026-12-04T00:00:00Z");
const command = { reason: "DAMAGED", note: "  Ghi chú  ", lines: [{ order_line_id: "line-1", quantity: 1 }], evidence: [], fresh: true };
const receipt = () => Response.json({ data: { contract_version: "care-return-intake-receipt.v1", case_id: caseId, order_id: order, created_at: new Date(start).toISOString() } }, { status: 201 });
function fixture() {
  let clock = start; let token: string | null = null; let who = owner; let history: object[] = [];
  let post: () => Promise<Response> = async () => receipt();
  const posts: RequestInit[] = [];
  const guard: IntakeGuard = { blocked: () => token !== null, matches: nonce => token === nonce,
    reserve: async nonce => { if (token !== null) throw new Error(); token = nonce; },
    release: async (nonce, current) => { if (token !== nonce || !current()) throw new Error(); token = null; } };
  const fetcher = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    if (url === "/api/auth/me") return Response.json({ authenticated: true, customerAccess: true, principal: { principalType: "CUSTOMER", principalId: who } });
    if (url === "/api/care-returns/returns/intakes") { posts.push(init!); return post(); }
    if (String(url).endsWith("/intakes")) return Response.json({ data: { contract_version: "care-customer-intakes.v1", order_id: order, observed_at: new Date(clock).toISOString(), order_admission_state: "NOT_QUERIED", items: history, has_more: false } });
    if (String(url).endsWith("/intake-options")) return Response.json({ data: { contract_version: "care-return-options.v1", order_id: order, captured_at: new Date(clock).toISOString(), eligibility_expires_at: new Date(clock + 600000).toISOString(), resolution: "RETURN_AND_REFUND", max_requested_lines: 50, max_evidence_files: 6, lines: [{ order_line_id: "line-1", sku: "OCOP", product_name: "Mè xửng", purchased_quantity: 3, order_reported_available_quantity: 2 }] } });
    throw new Error("Unexpected route");
  });
  const deps = { fetch: fetcher as typeof fetch, guard, uuid: () => crypto.randomUUID(), now: () => clock };
  const session = new ReturnCreateSession(deps);
  return { session, deps, guard, fetcher, posts, marker: () => token, corrupt: () => { token = "foreign"; }, now: (value: number) => { clock = value; }, who: (value: string) => { who = value; }, history: (value: object[]) => { history = value; }, post: (value: () => Promise<Response>) => { post = value; }, ready: async () => { session.mount(); await session.prepare(order); expect(session.getSnapshot().phase).toBe("ready"); } };
}
afterEach(() => { vi.unstubAllGlobals(); });
describe("first Return intake session safety", () => {
  it("renders only a gated-page initial form with lost-original warnings and no private envelope", () => {
    const html = renderToStaticMarkup(<CustomerReturnCreate />);
    expect(html).toContain("Tạo yêu cầu trả hàng mới"); expect(html).toContain("mất khóa"); expect(html).toContain("bộ nhớ trang");
    expect(html).not.toContain("Idempotency-Key"); expect(html).not.toContain('type="file"'); expect(html).not.toContain(order);
  });
  it("only reads on preparation and refuses retained records, including local cancellation", async () => {
    for (const state of ["PENDING_LOCAL", "CANCELLED_LOCAL", "CASE_COMMITTED"]) {
      const f = fixture(); f.history([{ intake_id: caseId, created_at: new Date(start).toISOString(), local_state: state, ...(state === "CASE_COMMITTED" ? { case_id: caseId } : {}) }]);
      f.session.mount(); await f.session.prepare(order); expect(f.session.getSnapshot().phase).toBe("idle"); expect(f.session.getSnapshot().message).toContain("Đơn đã có intake"); expect(f.posts).toHaveLength(0);
    }
    const f = fixture(); await f.ready(); expect(f.fetcher).toHaveBeenCalledTimes(4); expect(f.posts).toHaveLength(0); expect(f.marker()).toBeNull();
  });
  it("rejects stale, unknown-line, excessive and unconfirmed drafts before reserving identity", async () => {
    const f = fixture(); await f.ready();
    for (const input of [{ ...command, fresh: false }, { ...command, lines: [] }, { ...command, lines: [{ order_line_id: "foreign", quantity: 1 }] }, { ...command, lines: [{ order_line_id: "line-1", quantity: 3 }] }, { ...command, reason: "ế".repeat(17) }, { ...command, evidence: ["forged"] }]) { await f.session.submit(input); expect(f.marker()).toBeNull(); expect(f.posts).toHaveLength(0); }
    f.now(start + 180001); await f.session.submit(command); expect(f.posts).toHaveLength(0); expect(f.marker()).toBeNull();
  });
  it("preserves the chosen exchange on retry and never sends a replacement SKU", async () => {
    const f = fixture();
    await f.ready();
    f.post(async () => { throw new Error("lost acknowledgement"); });
    await f.session.submit({ ...command, resolution: "EXCHANGE_SAME_SKU" });
    await f.session.submit(command);
    expect(f.posts).toHaveLength(2);
    expect(f.posts[1].body).toBe(f.posts[0].body);
    expect(JSON.parse(String(f.posts[0].body))).toMatchObject({ requested_resolution: "EXCHANGE_SAME_SKU", lines: command.lines });
    expect(f.posts[0].body).not.toContain("replacement_sku");
  });
  it("freezes bytes/key once, blocks double submit and replays unchanged despite edits/stale options", async () => {
    const f = fixture(); await f.ready(); f.post(async () => { throw new Error("lost acknowledgement private text"); });
    await Promise.all([f.session.submit(command), f.session.submit(command)]);
    expect(f.posts).toHaveLength(1); expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.session.getSnapshot().message).not.toContain("private text");
    const original = f.posts[0]; const key = (original.headers as Record<string, string>)["Idempotency-Key"];
    expect(f.marker()).not.toBe(key); expect(f.marker()).toMatch(/^[a-f0-9-]{36}$/u); expect(f.session.getSnapshot().options).toBeUndefined();
    expect(JSON.parse(String(original.body))).toMatchObject({ order_id: order, customer_note: "Ghi chú", evidence_file_ids: [] });
    f.now(start + 3600000); await f.session.prepare(caseId); f.post(async () => receipt());
    await f.session.submit({ ...command, note: "changed", evidence: [caseId] });
    expect(f.posts).toHaveLength(2); expect(f.posts[1].body).toBe(original.body); expect(f.posts[1].headers).toEqual(original.headers);
    expect(f.session.getSnapshot().phase).toBe("committed"); expect(f.marker()).toBeNull(); await f.session.submit(command); expect(f.posts).toHaveLength(2);
  });
  it("does not infer rollback or reset keys on bad receipts and respects Retry-After", async () => {
    const f = fixture(); await f.ready(); f.post(async () => Response.json({ private: "provider" }, { status: 429, headers: { "retry-after": "5" } }));
    await f.session.submit(command); expect(f.session.getSnapshot().retryAt).toBe(start + 5000);
    await f.session.submit(); expect(f.posts).toHaveLength(1); f.now(start + 5001);
    f.post(async () => Response.json({ data: { contract_version: "care-return-intake-receipt.v1", order_id: caseId, case_id: caseId, created_at: new Date(start).toISOString() } }));
    await f.session.submit(); expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.marker()).not.toBeNull();
    f.post(async () => Response.json({ code: "CONFLICT" }, { status: 409 })); await f.session.submit(); const count = f.posts.length;
    f.session.conceal(); await f.session.submit(); expect(f.posts).toHaveLength(count); expect(f.session.getSnapshot().retryAllowed).toBe(false);
  });
  it("preserves marker across unmount/reload and never posts in lost-original mode", async () => {
    const f = fixture(); await f.ready(); f.post(async () => { throw new Error(); }); await f.session.submit(command);
    const token = f.marker(); f.session.dispose(); const next = new ReturnCreateSession(f.deps); next.mount();
    expect(next.getSnapshot().phase).toBe("blocked"); await next.prepare(order); await next.submit(command); expect(f.posts).toHaveLength(1); expect(f.marker()).toBe(token);
  });
  it("allows only the original memory session, not another tab, to retry or clear a marker", async () => {
    const f = fixture(); await f.ready(); f.post(async () => { throw new Error(); }); await f.session.submit(command);
    const other = new ReturnCreateSession(f.deps); other.mount(); expect(other.getSnapshot().phase).toBe("blocked");
    await other.submit(command); expect(f.posts).toHaveLength(1);
    f.corrupt(); f.session.observeGuard(); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.submit(); expect(f.posts).toHaveLength(1); expect(f.marker()).toBe("foreign");
  });
  it("serializes competing ready tabs before either can dispatch a create", async () => {
    const f = fixture(); await f.ready(); const other = new ReturnCreateSession(f.deps); other.mount(); await other.prepare(order);
    f.post(async () => { throw new Error(); }); await Promise.all([f.session.submit(command), other.submit(command)]);
    expect(f.posts).toHaveLength(1); expect([f.session.getSnapshot().phase, other.getSnapshot().phase].sort()).toEqual(["blocked", "uncertain"]);
  });
  it("does not use a superseded lookup or dispatch after leaving during guard reservation", async () => {
    const f = fixture(); f.session.mount(); const original = f.fetcher.getMockImplementation()!;
    let resolve!: (value: Response) => void;
    f.fetcher.mockImplementation(async (url, init) => String(url).endsWith("/intakes") ? new Promise(done => { resolve = done; }) : original(url, init));
    const lookup = f.session.prepare(order); await vi.waitFor(() => expect(resolve).toBeDefined()); f.session.cancelPreparation();
    resolve(Response.json({ data: { contract_version: "care-customer-intakes.v1", order_id: order, observed_at: new Date(start).toISOString(), order_admission_state: "NOT_QUERIED", items: [], has_more: false } })); await lookup;
    expect(f.session.getSnapshot().options).toBeUndefined(); expect(f.posts).toHaveLength(0);
    const g = fixture(); await g.ready(); let release!: () => void; const reserve = g.guard.reserve;
    g.guard.reserve = async nonce => { await new Promise<void>(done => { release = done; }); await reserve(nonce); };
    const submit = g.session.submit(command); await vi.waitFor(() => expect(release).toBeDefined()); g.session.dispose(); release(); await submit;
    expect(g.posts).toHaveLength(0); expect(g.marker()).not.toBeNull();
  });
  it("does not acknowledge late commits or clear guard after leaving the page", async () => {
    const f = fixture(); await f.ready(); let resolve!: (value: Response) => void;
    f.post(() => new Promise(done => { resolve = done; })); const pending = f.session.submit(command);
    await vi.waitFor(() => expect(f.posts).toHaveLength(1)); const token = f.marker(); f.session.dispose(); resolve(receipt()); await pending;
    expect(f.marker()).toBe(token); expect(f.session.getSnapshot().receipt).toBeUndefined();
  });
  it("conceals private state on session failure and refuses account switches before and after writes", async () => {
    const f = fixture(); await f.ready(); f.who(caseId); await f.session.submit(command); expect(f.posts).toHaveLength(0); expect(f.session.getSnapshot().phase).toBe("blocked"); expect(f.session.getSnapshot().options).toBeUndefined();
    const g = fixture(); await g.ready(); g.post(async () => { g.who(caseId); return receipt(); }); await g.session.submit(command);
    expect(g.posts).toHaveLength(1); expect(g.marker()).not.toBeNull(); expect(g.session.getSnapshot().phase).toBe("blocked"); expect(g.session.getSnapshot().receipt).toBeUndefined();
    const h = fixture(); await h.ready(); h.fetcher.mockImplementationOnce(async () => Response.json({}, { status: 401 })); await h.session.submit(command);
    expect(h.session.getSnapshot().options).toBeUndefined(); expect(h.posts).toHaveLength(0); expect(h.marker()).toBeNull();
  });
  it("keeps an unresolved guard when cleanup fails, even after receiving a valid local receipt", async () => {
    const f = fixture(); f.guard.release = async () => { throw new Error(); }; await f.ready(); await f.session.submit(command);
    expect(f.session.getSnapshot().phase).toBe("committed"); expect(f.session.getSnapshot().message).toContain("chưa được gỡ"); expect(f.marker()).not.toBeNull();
  });
  it("fails closed without local storage or secure Web Locks and stores only an opaque nonce", async () => {
    const store = new Map<string, string>();
    vi.stubGlobal("localStorage", { getItem: (key: string) => store.get(key) ?? null, setItem: (key: string, value: string) => store.set(key, value), removeItem: (key: string) => store.delete(key) });
    vi.stubGlobal("isSecureContext", true); vi.stubGlobal("navigator", { locks: { request: async (_: string, __: object, run: (lock: object) => void) => run({}) } });
    const guard = browserIntakeGuard(); await guard.reserve(caseId); expect([...store.entries()]).toEqual([[intakeGuardKey, caseId]]);
    await expect(guard.reserve(owner)).rejects.toThrow(); await expect(guard.release(owner, () => true)).rejects.toThrow(); await expect(guard.release(caseId, () => false)).rejects.toThrow();
    await guard.release(caseId, () => true); expect(store.size).toBe(0);
    vi.stubGlobal("navigator", {}); expect(() => guard.blocked()).toThrow(); await expect(guard.reserve(caseId)).rejects.toThrow();
  });
});
