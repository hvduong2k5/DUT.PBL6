import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { handleAdminInventory } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn(),
}));

const receipt = {
  skuId: "sku-1",
  batchMode: "NEW",
  supplierId: "b2222222-2222-2222-2222-222222222222",
  batchCode: "LOT-01",
  manufacturingDate: "2026-10-01",
  expiresAt: "2027-01-01",
  quantity: 10,
  sourceReference: "PO-100",
  expectedRevision: 2,
  idempotencyKey: "receipt-operation-0001",
};

describe("Inventory workbench transport", () => {
  beforeEach(() => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("WEB_PUBLIC_URL", "https://store.test");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://identity.test/api/v1");
    vi.stubEnv("ADMIN_API_UPSTREAM_URL", "https://legacy.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue({
      permissions: ["INVENTORY_VIEW", "WAREHOUSE_WORKBENCH_VIEW", "INVENTORY_RECEIPT_CREATE"],
      scopes: [{ resource: "INVENTORY", level: "ASSIGNED_ONLY" }],
    } as Awaited<ReturnType<typeof requireEmployeeSession>>);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("routes OIDC management reads directly through the authenticated gateway route", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED", "true");
    vi.mocked(requireEmployeeSession).mockResolvedValue({
      permissions: ["INVENTORY_VIEW", "INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"],
      scopes: [{ resource: "INVENTORY", level: "ASSIGNED_ONLY" }],
    } as Awaited<ReturnType<typeof requireEmployeeSession>>);
    const fetcher = vi.fn(async (_url: string) => Response.json({ skus: [], recentMovements: [] }));
    vi.stubGlobal("fetch", fetcher);
    const req = new NextRequest("https://store.test/api/admin/inventory/skus");
    expect((await handleAdminInventory(req, ["skus"])).status).toBe(200);
    expect(fetcher.mock.calls[0][0]).toBe("https://legacy.test/api/v1/admin/inventory/workbench?view=management");
  });

  it("reads management balances from Identity, never forwarding a different SKU or movement history", async () => {
    vi.stubEnv("WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED", "true");
    const req = new NextRequest("https://store.test/api/admin/inventory/skus");
    const fetcher = vi.fn(async (_url: string) => Response.json({
      skus: [{ skuId: "MX", skuCode: "MX", balance: { available: 3, onHand: 4, reserved: 1 }, batches: [] }],
      recentMovements: [],
    }));
    vi.stubGlobal("fetch", fetcher);
    expect((await handleAdminInventory(req, ["skus"])).status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
    vi.mocked(requireEmployeeSession).mockResolvedValue({
      permissions: ["INVENTORY_VIEW", "INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"],
      scopes: [{ resource: "INVENTORY", level: "ASSIGNED_ONLY" }],
    } as Awaited<ReturnType<typeof requireEmployeeSession>>);
    expect(await (await handleAdminInventory(req, ["skus"])).json()).toMatchObject({ items: [{ skuId: "MX", available: 3 }] });
    expect(fetcher.mock.calls[0][0]).toBe("https://identity.test/api/v1/admin/inventory-api/workbench?view=management");
    expect((await handleAdminInventory(req, ["skus", "other"])).status).toBe(404);
    expect(await (await handleAdminInventory(req, ["skus", "MX"])).json()).toMatchObject({ balance: { reserved: 1 } });
    fetcher.mockResolvedValueOnce(Response.json({ skus: [], recentMovements: [{}] }));
    expect((await handleAdminInventory(req, ["skus"])).status).toBe(503);
  });

  it.each([
    { enabled: undefined, target: "https://legacy.test/api/v1/admin/inventory" },
    { enabled: "true", target: "https://identity.test/api/v1/admin/inventory-api" },
  ])("routes workbench reads and receipt writes with rollout flag $enabled", async ({ enabled, target }) => {
    vi.stubEnv("WAREHOUSE_SCOPED_INVENTORY_BFF_ENABLED", enabled);
    const fetcher = vi.fn().mockImplementation(async () => Response.json({ status: "APPLIED", operationId: "receipt-001", revision: 3 }));
    vi.stubGlobal("fetch", fetcher);
    const headers = { Cookie: "OMAMA_SESSION=staff-fixture", Origin: "https://store.test" };
    const url = "https://store.test/api/admin/inventory/workbench";

    expect((await handleAdminInventory(new NextRequest(url, { headers }), ["workbench"])).status).toBe(200);
    const write = new NextRequest(`${url}/receipts`, { method: "POST", headers, body: JSON.stringify(receipt) });
    expect((await handleAdminInventory(write, ["workbench", "receipts"])).status).toBe(200);
    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(fetcher.mock.calls[0][0]).toBe(`${target}/workbench`);
    const [writeUrl, options] = fetcher.mock.calls[1];
    expect(writeUrl).toBe(`${target}/workbench/receipts`);
    expect(options.method).toBe("POST");
    expect(options.headers.get("Cookie")).toBe("OMAMA_SESSION=staff-fixture");
    expect(options.headers.get("Idempotency-Key")).toBe(receipt.idempotencyKey);
  });
});
