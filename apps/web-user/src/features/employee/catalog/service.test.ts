import { afterEach, describe, expect, it, vi } from "vitest";
import { adminCatalogService } from "./service";

function page(start: number, size: number) {
  return Response.json({
    items: Array.from({ length: size }, (_, i) => ({ productId: String(start + i) })),
    statusCounts: [{ status: "ON_SALE", count: 51, label: "Đang bán" }],
  });
}

afterEach(() => { vi.unstubAllGlobals(); });

describe("admin product filters", () => {
  it("includes products from later pages and one All tab", async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(page(1, 50)).mockResolvedValueOnce(page(51, 1));
    vi.stubGlobal("fetch", fetcher);
    const result = await adminCatalogService.products();
    expect(result.items.at(-1)?.productId).toBe("51");
    expect(result.statusCounts[0]).toMatchObject({ status: "ALL", count: 51 });
    expect(fetcher.mock.calls[1][0]).toBe("/api/admin/catalog/products?page=2&pageSize=50");
  });
  it("stops if the upstream ignores pagination", async () => {
    vi.stubGlobal("fetch", async () => page(1, 50));
    await expect(adminCatalogService.products()).rejects.toMatchObject({ status: 503 });
  });
});
