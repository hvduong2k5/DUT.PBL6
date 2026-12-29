import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { handleAdminCatalog } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn()
}));

function product(index: number) {
  return {
    productId: `prod-${index}`, name: `Product ${index}`, categoryId: "cat-1", categoryName: "Category",
    saleStatus: "ON_SALE", saleStatusLabel: "Đang bán", skuCount: 1, onSaleSkuCount: 1,
    basePriceFromVnd: 1000, foodInformationComplete: false, updatedAt: "2026-12-26T00:00:00Z", revision: 1
  };
}

function pagePayload(total: number, page: number, pageSize: number) {
  const start = (page - 1) * pageSize;
  const items = Array.from({ length: Math.max(0, Math.min(pageSize, total - start)) }, (_, i) => product(start + i + 1));
  return { data: { items, statusCounts: [{ status: "ON_SALE", label: "Đang bán", count: total }], categories: [], calculatedAt: "2026-12-26T00:00:00Z", page, pageSize, total } };
}

describe("admin catalog product list", () => {
  beforeEach(() => {
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue({ roles: ["ADMIN"], permissions: ["PRODUCT_VIEW"] } as unknown as EmployeeSession);
  });
  afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); vi.resetAllMocks(); });

  it("loads every page so summary counts match statusCounts, not the 20-item default page", async () => {
    const fetcher = vi.fn(async (url: string) => {
      const parsed = new URL(url);
      return Response.json(pagePayload(150, Number(parsed.searchParams.get("page")), Number(parsed.searchParams.get("pageSize"))));
    });
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/products"), ["products"]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.items).toHaveLength(150);
    expect(body.statusCounts).toContainEqual({ status: "ON_SALE", label: "Đang bán", count: 150 });
    expect(fetcher).toHaveBeenCalledTimes(2);
  });

  it("keeps explicit pagination as a single upstream page", async () => {
    const fetcher = vi.fn(async (url: string) => {
      const parsed = new URL(url);
      return Response.json(pagePayload(47, Number(parsed.searchParams.get("page")), Number(parsed.searchParams.get("pageSize"))));
    });
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/products?page=1&pageSize=20"), ["products"]);
    const body = await response.json();
    expect(body.items).toHaveLength(20);
    expect(body.page).toBe(1);
    expect(body.pageSize).toBe(20);
    expect(body.total).toBe(47);
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("forwards categoryId and foodComplete in explicit pagination", async () => {
    const fetcher = vi.fn(async (url: string) => {
      const parsed = new URL(url);
      expect(parsed.searchParams.get("categoryId")).toBe("cat-9");
      expect(parsed.searchParams.get("foodComplete")).toBe("false");
      return Response.json(pagePayload(3, 1, 20));
    });
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/products?page=1&pageSize=20&categoryId=cat-9&foodComplete=false"), ["products"]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.total).toBe(3);
  });

  it("allows GET on a single SKU detail instead of returning 405", async () => {
    const fetcher = vi.fn(async (url: string) => {
      expect(url).toContain("/admin/catalog/products/prod-1/skus/sku-1");
      return Response.json({ data: { variantId: "sku-1", productId: "prod-1", skuCode: "SKU-1", name: "Variant", weightValue: 500, weightUnit: "GRAM", flavor: null, packagingType: "HOP_GIAY_KRAFT", shelfLifeDays: 30, listingStatus: "ACTIVE", stockStatus: "IN_STOCK", stockAvailable: 4, price: { currencyCode: "VND", units: 1000, nanos: 0 }, priceVersion: 2 } });
    });
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/products/prod-1/skus/sku-1"), ["products", "prod-1", "skus", "sku-1"]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.data.variantId).toBe("sku-1");
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("allows the new price and image-review subresource methods", async () => {
    const calls: Array<{ url: string; method: string }> = [];
    const fetcher = vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, method: init?.method ?? "GET" });
      return Response.json({ data: { ok: true } });
    });
    vi.stubGlobal("fetch", fetcher);

    const putPrices = await handleAdminCatalog(
      new NextRequest("https://store.test/api/admin/catalog/products/prod-1/skus/sku-1/prices", { method: "PUT", body: JSON.stringify({ expectedVariantVersion: 1, prices: [{ channel: "D2C_WEB", amountUnits: 5000 }] }), headers: { "content-type": "application/json" } }),
      ["products", "prod-1", "skus", "sku-1", "prices"]
    );
    expect(putPrices.status).toBe(200);

    const postPrice = await handleAdminCatalog(
      new NextRequest("https://store.test/api/admin/catalog/products/prod-1/skus/sku-1/prices", { method: "POST", body: JSON.stringify({ channel: "D2C_WEB", amountUnits: 6000, effectiveFrom: "2027-01-01T00:00:00Z" }), headers: { "content-type": "application/json" } }),
      ["products", "prod-1", "skus", "sku-1", "prices"]
    );
    expect(postPrice.status).toBe(200);

    const deletePrice = await handleAdminCatalog(
      new NextRequest("https://store.test/api/admin/catalog/products/prod-1/skus/sku-1/prices/price-1", { method: "DELETE" }),
      ["products", "prod-1", "skus", "sku-1", "prices", "price-1"]
    );
    expect(deletePrice.status).toBe(200);

    const reviewImage = await handleAdminCatalog(
      new NextRequest("https://store.test/api/admin/catalog/products/prod-1/images/img-1/review", { method: "POST", body: JSON.stringify({ decision: "APPROVED", expectedVersion: 1 }), headers: { "content-type": "application/json" } }),
      ["products", "prod-1", "images", "img-1", "review"]
    );
    expect(reviewImage.status).toBe(200);

    expect(calls.map((call) => call.method)).toEqual(["PUT", "POST", "DELETE", "POST"]);
    expect(calls[2]?.url).toContain("/skus/sku-1/prices/price-1");
    expect(calls[3]?.url).toContain("/images/img-1/review");
  });

  it("rejects unsupported subresource methods with 405", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ data: {} })));
    const response = await handleAdminCatalog(
      new NextRequest("https://store.test/api/admin/catalog/products/prod-1/skus/sku-1", { method: "DELETE" }),
      ["products", "prod-1", "skus", "sku-1"]
    );
    expect(response.status).toBe(405);
  });

  it("maps stock-projections and forwards q, linked, page and pageSize", async () => {
    const fetcher = vi.fn(async (url: string) => {
      const parsed = new URL(url);
      expect(parsed.pathname).toContain("/admin/catalog/stock-projections");
      expect(parsed.searchParams.get("q")).toBe("INV");
      expect(parsed.searchParams.get("linked")).toBe("true");
      expect(parsed.searchParams.get("page")).toBe("2");
      expect(parsed.searchParams.get("pageSize")).toBe("20");
      return Response.json({
        data: {
          items: [{ skuCode: "INV-1", sellableQuantity: 7, linkedVariantCount: 2, syncedAt: "2026-12-26T01:00:00Z", inventoryVersion: 3, sourceUpdatedAt: "2026-12-26T00:30:00Z" }],
          page: 2, pageSize: 20, total: 21
        }
      });
    });
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/stock-projections?q=INV&linked=true&page=2&pageSize=20"), ["stock-projections"]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.page).toBe(2);
    expect(body.pageSize).toBe(20);
    expect(body.total).toBe(21);
    expect(body.items).toEqual([{ skuCode: "INV-1", sellableQuantity: 7, linkedVariantCount: 2, syncedAt: "2026-12-26T01:00:00Z", inventoryVersion: 3, sourceUpdatedAt: "2026-12-26T00:30:00Z" }]);
  });

  it("maps detail approval, listing, image review fields and sku inventory code", async () => {
    const fetcher = vi.fn(async () => Response.json({
      data: {
        ...product(1),
        slug: "product-1", description: "Desc", ocopStar: 4, ocopCertificateNo: "OCOP-1", story: "Story",
        approvalStatus: "APPROVED", listingStatus: "ACTIVE",
        images: [{ imageId: "img-1", url: "https://cdn.test/a.webp", altText: "Alt", role: "COVER", position: 0, mediaStatus: "PENDING_REVIEW", scanStatus: "PASSED", revision: 5 }],
        skus: [{ skuId: "sku-1", skuCode: "SKU-1", inventorySkuCode: "INV-1", label: "Variant 1", weightGrams: 500, flavor: "Original", packageType: "hop giay kraft", basePriceVnd: 1000, currency: "VND", saleStatus: "ON_SALE", saleStatusLabel: "Đang bán", updatedAt: "2026-12-26T00:00:00Z", revision: 3 }]
      }
    }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminCatalog(new NextRequest("https://store.test/api/admin/catalog/products/prod-1"), ["products", "prod-1"]);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body.approvalStatus).toBe("APPROVED");
    expect(body.listingStatus).toBe("ACTIVE");
    expect(body.images[0]).toMatchObject({ mediaStatus: "PENDING_REVIEW", scanStatus: "PASSED", revision: 5 });
    expect(body.skus[0]).toMatchObject({ inventorySkuCode: "INV-1" });
  });
});
