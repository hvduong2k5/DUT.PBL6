import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { bindReceipt, parseGoodsContext, prepareGoodsCommand } from "./model";
import { GoodsSession } from "./session";
import { GoodsSnapshot } from "./workbench";
import { contextFixture as context, receiptFixture as receipt, lineID, ownerID, requestID } from "./fixture.test-data";

function setup() {
  let guard: string | undefined; let employee = ownerID; let time = 1000;
  const posts: RequestInit[] = []; let postReply: () => Response | Promise<Response> = () => Response.json({ data: receipt }, { status: 201 });
  let readReply: () => Response | Promise<Response> = () => Response.json({ data: context });
  const fetcher = vi.fn(async (url: RequestInfo | URL, init?: RequestInit) => {
    if (url === "/api/admin/session") return Response.json({ authenticated: true, employee: { employeeId: employee }, permissions: ["RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE"] });
    if (init?.method === "POST") { posts.push(init); return postReply(); }
    return readReply();
  });
  const session = new GoodsSession({ fetch: fetcher as typeof fetch, now: () => time, uuid: () => crypto.randomUUID(), guard: {
    blocked: () => !!guard, matches: n => guard === n,
    reserve: async n => { if (guard) throw new Error(); guard = n; },
    release: async (n, current) => { if (!current() || n !== guard) throw new Error(); guard = undefined; },
  } }, ownerID);
  session.mount();
  return { session, posts, fetcher, guard: () => guard, setGuard: () => { guard = "other-tab"; }, clearGuard: () => { guard = undefined; }, employee: (id: string) => { employee = id; }, time: (n: number) => { time = n; }, postReply: (fn: typeof postReply) => { postReply = fn; }, readReply: (fn: typeof readReply) => { readReply = fn; } };
}
describe("warehouse receiving model and presentation", () => {
  it("validates closed context, explicit actual counts and receipt scope without restocking", () => {
    expect(parseGoodsContext({ data: context }, requestID)).toEqual(context);
    expect(prepareGoodsCommand(context, { [lineID]: "1" }, " Counted ").reason).toBe("Counted");
    for (const q of ["", "-1", "1.1", "3", "01", "0"]) expect(() => prepareGoodsCommand(context, { [lineID]: q }, "Counted")).toThrow();
    expect(() => prepareGoodsCommand(context, { [lineID]: "1" }, "é".repeat(501))).toThrow();
    const two = { ...context, approved_lines: [...context.approved_lines, { case_line_id: ownerID, order_line_id: "line-2", sku: "OCOP-2", approved_quantity: 1 }] };
    expect(prepareGoodsCommand(two, { [lineID]: "1", [ownerID]: "0" }, "Partial package count").lines).toHaveLength(2);
    expect(() => prepareGoodsCommand(two, { [lineID]: "1" }, "Missing count")).toThrow();
    for (const bad of [{ ...context, private: "secret" }, { ...context, approved_lines: [...context.approved_lines, ...context.approved_lines] }, { ...context, receipt: { ...receipt, scope_hash: "b".repeat(64) } }, { ...context, receipt: { ...receipt, lines: [{ case_line_id: lineID, received_quantity: 3 }] } }]) expect(() => parseGoodsContext({ data: bad }, requestID)).toThrow();
    expect(() => bindReceipt({ ...receipt, received_by: requestID }, context, undefined, ownerID)).toThrow();
    const html = renderToStaticMarkup(<GoodsSnapshot context={context} receipt={receipt} />);
    expect(html).toContain("Đã nhận — chờ kiểm nhận"); expect(html).not.toContain("RECEIVED_PENDING_INSPECTION"); expect(html).toContain("không phải kiểm nhận đạt"); expect(html).toContain("không tự từ chối hoàn tiền"); expect(html).not.toContain("Hoàn tiền thành công");
  });
});
describe("original warehouse command state machine", () => {
  it("requires fresh observed registration, explicit confirmation and preserves receipt semantics", async () => {
    const f = setup(); await f.session.submit({ [lineID]: "1" }, "Counted", true); expect(f.posts).toHaveLength(0);
    await f.session.lookup(requestID); expect(f.session.getSnapshot().phase).toBe("ready");
    await f.session.submit({ [lineID]: "3" }, "Counted", true); expect(f.posts).toHaveLength(0);
    await f.session.submit({ [lineID]: "1" }, "Counted", true); expect(f.session.getSnapshot().phase).toBe("received"); expect(f.guard()).toBeUndefined();
    expect(JSON.parse(String(f.posts[0].body))).toEqual({ scope_hash: context.registration.scope_hash, reason: "Counted", lines: receipt.lines });
    await f.session.submit({}, "Changed", true); expect(f.posts).toHaveLength(1);
  });
  it("lost acknowledgement keeps exact key/body even after read; read cannot prove private reason", async () => {
    const f = setup(); f.postReply(() => { throw new Error("lost ack"); });
    await f.session.lookup(requestID); await f.session.submit({ [lineID]: "1" }, "Original private reason", true);
    expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.guard()).toBeTruthy();
    f.readReply(() => Response.json({ data: { ...context, receipt } })); await f.session.lookup(ownerID);
    expect(f.session.hasOriginal()).toBe(true); expect(f.session.getSnapshot().receipt).toEqual(receipt);
    f.postReply(() => Response.json({ data: receipt })); await f.session.submit({ [lineID]: "2" }, "Changed reason", true);
    expect(f.posts[1].headers).toEqual(f.posts[0].headers); expect(f.posts[1].body).toBe(f.posts[0].body); expect(f.session.getSnapshot().phase).toBe("received"); expect(f.guard()).toBeUndefined();
  });
  it("404, foreign receipt, conflict and reload never create a replacement command", async () => {
    const f = setup(); f.readReply(() => new Response(null, { status: 404 })); await f.session.lookup(requestID);
    await f.session.submit({ [lineID]: "1" }, "Counted", true); expect(f.posts).toHaveLength(0);
    f.readReply(() => Response.json({ data: context })); await f.session.lookup(requestID);
    f.postReply(() => new Response(null, { status: 409 })); await f.session.submit({ [lineID]: "1" }, "Counted", true); await f.session.submit(); expect(f.posts).toHaveLength(1);
    f.readReply(() => Response.json({ data: { ...context, receipt: { ...receipt, received_by: requestID } } })); await f.session.lookup(requestID); expect(f.session.getSnapshot().receipt).toBeUndefined();
    f.session.dispose(); f.session.mount(); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.lookup(requestID); await f.session.submit({ [lineID]: "1" }, "Replacement", true); expect(f.posts).toHaveLength(1);
  });
  it("blocks changed employees, hides late data and enforces cooldown/stale lookup", async () => {
    const f = setup(); await f.session.lookup(requestID); f.employee(requestID); await f.session.submit({ [lineID]: "1" }, "Counted", true); expect(f.posts).toHaveLength(0);
    f.employee(ownerID); await f.session.lookup(requestID); f.time(182000); await f.session.submit({ [lineID]: "1" }, "Counted", true); expect(f.posts).toHaveLength(0);
    let resolve!: (r: Response) => void; f.readReply(() => new Promise(r => { resolve = r; })); const pending = f.session.lookup(requestID); await vi.waitFor(() => expect(resolve).toBeTypeOf("function")); f.session.conceal(); resolve(Response.json({ data: context })); await pending; expect(f.session.getSnapshot().context).toBeUndefined();
    f.readReply(() => Response.json({ data: context })); await f.session.lookup(requestID); f.postReply(() => new Response(null, { status: 429, headers: { "Retry-After": "3" } })); await f.session.submit({ [lineID]: "1" }, "Counted", true); await f.session.submit(); expect(f.posts).toHaveLength(1); f.time(186000); f.postReply(() => Response.json({ data: receipt })); await f.session.submit(); expect(f.posts).toHaveLength(2);
  });
  it("cross-tab guard and hide invalidate disclosure without silently clearing unresolved evidence", async () => {
    const f = setup(); await f.session.lookup(requestID); f.postReply(() => { throw new Error(); }); await f.session.submit({ [lineID]: "1" }, "Counted", true);
    f.session.conceal(); expect(f.session.getSnapshot().context).toBeUndefined(); expect(f.session.hasOriginal()).toBe(true);
    f.setGuard(); f.session.observeGuard(); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.submit(); expect(f.posts).toHaveLength(1);
    f.clearGuard(); await f.session.lookup(requestID); expect(f.session.getSnapshot().phase).toBe("blocked"); await f.session.submit({ [lineID]: "1" }, "Replacement", true); expect(f.posts).toHaveLength(1);
  });
  it("changed employee after a committed POST does not disclose or release the original guard", async () => {
    const f = setup(); await f.session.lookup(requestID);
    f.postReply(() => { f.employee(requestID); return Response.json({ data: receipt }, { status: 201 }); });
    await f.session.submit({ [lineID]: "1" }, "Counted", true);
    expect(f.session.getSnapshot().phase).toBe("uncertain"); expect(f.session.getSnapshot().receipt).toBeUndefined(); expect(f.guard()).toBeTruthy(); expect(f.session.hasOriginal()).toBe(true);
    await f.session.submit(); expect(f.posts).toHaveLength(1);
  });
});
