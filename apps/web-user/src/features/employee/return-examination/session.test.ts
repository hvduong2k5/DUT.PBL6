import { describe, expect, it, vi } from "vitest";
import { ExaminationSession } from "./session";
import { context, examination, lineID, ownerID, requestID } from "./fixture.test-data";

function setup() {
  let guard: string | undefined; let employee = ownerID; let time = 1000;
  const posts: RequestInit[] = []; let postReply: () => Response | Promise<Response> = () => Response.json({ data: examination }, { status: 201 });
  let readReply: () => Response | Promise<Response> = () => Response.json({ data: context });
  const fetcher = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    if (url === "/api/admin/session") return Response.json({ authenticated: true, employee: { employeeId: employee }, permissions: ["RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"] });
    if (init?.method === "POST") { posts.push(init); return postReply(); }
    return readReply();
  });
  const session = new ExaminationSession({ fetch: fetcher as typeof fetch, now: () => time, uuid: () => crypto.randomUUID(), guard: {
    blocked: () => !!guard, matches: n => guard === n,
    reserve: async n => { if (guard) throw new Error(); guard = n; },
    release: async (n, current) => { if (!current() || n !== guard) throw new Error(); guard = undefined; },
  } }, ownerID);
  session.mount();
  return { session, posts, fetcher, guard: () => guard, setGuard: () => { guard = "other-tab"; }, clearGuard: () => { guard = undefined; }, employee: (id: string) => { employee = id; }, time: (n: number) => { time = n; }, postReply: (fn: typeof postReply) => { postReply = fn; }, readReply: (fn: typeof readReply) => { readReply = fn; } };
}
describe("original warehouse examination command state machine", () => {
  it("hides late committed acknowledgement and retains the guard until exact replay", async () => {
    const f = setup(); await f.session.lookup(requestID);
    let resolve!: (r: Response) => void; f.postReply(() => new Promise(r => { resolve = r; }));
    const pending = f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Observed", true);
    await vi.waitFor(() => expect(resolve).toBeTypeOf("function")); f.session.conceal(); resolve(Response.json({ data: examination }, { status: 201 })); await pending;
    expect(f.session.getSnapshot().examination).toBeUndefined(); expect(f.session.hasOriginal()).toBe(true); expect(f.guard()).toBeTruthy();
    f.postReply(() => Response.json({ data: examination })); await f.session.submit();
    expect(f.posts[1].body).toBe(f.posts[0].body); expect(f.posts[1].headers).toEqual(f.posts[0].headers); expect(f.guard()).toBeUndefined(); expect(f.session.getSnapshot().phase).toBe("recorded");
  });
  it("requires fresh observed registration, explicit confirmation and preserves examination semantics", async () => {
    const f = setup(); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.posts).toHaveLength(0);
    await f.session.lookup(requestID); expect(f.session.getSnapshot().phase).toBe("ready");
    await f.session.submit({ [lineID]: { intact: "3", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.posts).toHaveLength(0);
    await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.session.getSnapshot().phase).toBe("recorded"); expect(f.guard()).toBeUndefined();
    expect(JSON.parse(String(f.posts[0].body))).toEqual({ scope_hash: context.registration.scope_hash, goods_receipt_id: context.goods_receipt.receipt_id, reason: "Counted", lines: examination.lines });
    await f.session.submit({}, "Changed", true); expect(f.posts).toHaveLength(1);
  });
  it("lost acknowledgement keeps exact key/body even after read; read cannot prove private reason", async () => {
    const f = setup(); f.postReply(() => { throw new Error("lost ack"); });
    await f.session.lookup(requestID); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Original private reason", true);
    expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.guard()).toBeTruthy();
    f.readReply(() => Response.json({ data: { ...context, examination } })); await f.session.lookup(ownerID);
    expect(f.session.hasOriginal()).toBe(true); expect(f.session.getSnapshot().examination).toEqual(examination);
    f.postReply(() => Response.json({ data: examination })); await f.session.submit({ [lineID]: { intact: "2", damaged: "0", undetermined: "0" } }, "Changed reason", true);
    expect(f.posts[1].headers).toEqual(f.posts[0].headers); expect(f.posts[1].body).toBe(f.posts[0].body); expect(f.session.getSnapshot().phase).toBe("recorded"); expect(f.guard()).toBeUndefined();
  });
  it("404, foreign examination, conflict and reload never create a replacement command", async () => {
    const f = setup(); f.readReply(() => new Response(null, { status: 404 })); await f.session.lookup(requestID);
    await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.posts).toHaveLength(0);
    f.readReply(() => Response.json({ data: context })); await f.session.lookup(requestID);
    f.postReply(() => new Response(null, { status: 409 })); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); await f.session.submit(); expect(f.posts).toHaveLength(1);
    f.readReply(() => Response.json({ data: { ...context, examination: { ...examination, inspected_by: requestID } } })); await f.session.lookup(requestID); expect(f.session.getSnapshot().examination).toBeUndefined();
    f.session.dispose(); f.session.mount(); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.lookup(requestID); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Replacement", true); expect(f.posts).toHaveLength(1);
  });
  it("blocks changed employees, hides late data and enforces cooldown/stale lookup", async () => {
    const f = setup(); await f.session.lookup(requestID); f.employee(requestID); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.posts).toHaveLength(0);
    f.employee(ownerID); await f.session.lookup(requestID); f.time(182000); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); expect(f.posts).toHaveLength(0);
    let resolve!: (r: Response) => void; f.readReply(() => new Promise(r => { resolve = r; })); const pending = f.session.lookup(requestID); await vi.waitFor(() => expect(resolve).toBeTypeOf("function")); f.session.conceal(); resolve(Response.json({ data: context })); await pending; expect(f.session.getSnapshot().context).toBeUndefined();
    f.readReply(() => Response.json({ data: context })); await f.session.lookup(requestID); f.postReply(() => new Response(null, { status: 429, headers: { "Retry-After": "3" } })); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true); await f.session.submit(); expect(f.posts).toHaveLength(1); f.time(186000); f.postReply(() => Response.json({ data: examination })); await f.session.submit(); expect(f.posts).toHaveLength(2);
  });
  it("cross-tab guard and hide invalidate disclosure without silently clearing unresolved evidence", async () => {
    const f = setup(); await f.session.lookup(requestID); f.postReply(() => { throw new Error(); }); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true);
    f.session.conceal(); expect(f.session.getSnapshot().context).toBeUndefined(); expect(f.session.hasOriginal()).toBe(true);
    f.setGuard(); f.session.observeGuard(); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.submit(); expect(f.posts).toHaveLength(1);
    f.clearGuard(); await f.session.lookup(requestID); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Replacement", true); expect(f.posts).toHaveLength(1);
  });
  it("changed employee after a committed POST does not disclose or release the original guard", async () => {
    const f = setup(); await f.session.lookup(requestID);
    f.postReply(() => { f.employee(requestID); return Response.json({ data: examination }, { status: 201 }); });
    await f.session.submit({ [lineID]: { intact: "1", damaged: "0", undetermined: "0" } }, "Counted", true);
    expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.session.getSnapshot().examination).toBeUndefined(); expect(f.guard()).toBeTruthy(); expect(f.session.hasOriginal()).toBe(true);
    await f.session.submit(); expect(f.posts).toHaveLength(1);
  });
});


