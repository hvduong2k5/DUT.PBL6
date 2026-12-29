import { afterEach, describe, expect, it, vi } from "vitest";
import { codService, type CodRow } from "./service";

describe("COD throttling", () => {
  afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals(); });

  it("retries the same page once after a throttled read", async () => {
    vi.useFakeTimers();
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({}, { status: 429 }))
      .mockResolvedValueOnce(Response.json({ items: [], has_more: false }));
    vi.stubGlobal("fetch", fetch);
    const page = codService.list(2, new AbortController().signal);
    await vi.advanceTimersByTimeAsync(4999);
    expect(fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect((await page).items).toEqual([]);
    expect(fetch.mock.calls.map(([url]) => url)).toEqual(Array(2).fill("/api/admin/payments/cod-settlements?page=2"));
  });

  it("does not repeat a settlement on a throttled response", async () => {
    const fetch = vi.fn().mockResolvedValue(Response.json({}, { status: 429 }));
    vi.stubGlobal("fetch", fetch);
    await expect(codService.settle({ order_id: "order", shipment_id: "shipment", version: 1 } as CodRow, "QA-1", 52000, "key")).rejects.toMatchObject({ status: 429 });
    expect(fetch).toHaveBeenCalledTimes(1);
  });
});
