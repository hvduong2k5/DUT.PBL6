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
  return { data: { items, statusCounts: [{ status: "ON_SALE", label: "Đang bán", count: total }], categories: [], calculatedAt: "2026-12-26T00:00:00Z" } };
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
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
});
