import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { handleAdminShipping } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn(),
}));

const shipments = [
  { shipment_id: "02aefafc-4ef8-445a-96e0-f93c366e22c3", order_id: "f52d29ae-2877-41fc-a23f-e1bb2c464d98", cod_amount_vnd: 372000 },
  { shipment_id: "6dfb4426-3e92-4971-8d70-4ecfbb55801e", order_id: "f1006880-c637-4560-ab62-b43d14cfc22e", cod_amount_vnd: 0 },
].map((item) => ({ ...item, carrier_code: "FAKE", status: "CREATED", revision: 2 }));

function request() {
  return new NextRequest("https://store.test/api/admin/shipping/shipments", {
    headers: { Cookie: "oma_access_token=staff-fixture" },
  });
}

describe("Shipping management BFF", () => {
  beforeEach(() => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "");
    vi.stubEnv("ADMIN_API_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue({
      permissions: ["SHIPMENT_VIEW", "SHIPMENT_MANAGEMENT_VIEW"],
    } as Awaited<ReturnType<typeof requireEmployeeSession>>);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.unstubAllEnvs();
    vi.resetAllMocks();
  });

  it("loads the two QA shipments through the Identity relay", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ items: shipments }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminShipping(request(), ["shipments"]);
    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect((await response.json()).items).toMatchObject(shipments.map((item) => ({
      shipmentId: item.shipment_id, orderId: item.order_id, providerCode: "FAKE", codAmountVnd: item.cod_amount_vnd,
    })));
    const [url, options] = fetcher.mock.calls[0];
    expect(url).toBe("https://gateway.test/api/v1/admin/shipping-api/shipments");
    expect(options.headers.get("Authorization")).toBe("Bearer staff-fixture");
  });

  it("loads shipment detail and masks the recipient without the sensitive permission", async () => {
    const item = shipments[0];
    const fetcher = vi.fn().mockResolvedValue(Response.json({
      shipment: { ...item, recipient: { name: "Fixture Recipient", phone: "0000000000" }, checkout_fee_vnd: 27000 },
      tracking_events: [],
    }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleAdminShipping(request(), ["shipments", item.shipment_id]);
    expect(response.status).toBe(200);
    expect(fetcher.mock.calls[0][0]).toBe(`https://gateway.test/api/v1/admin/shipping-api/shipments/${item.shipment_id}`);
    const result = await response.json();
    expect(result).toMatchObject({ recipient: { masked: true }, fees: { checkoutFeeVnd: 27000 } });
    expect(JSON.stringify(result)).not.toContain("Fixture Recipient");
  });

  it("requires management permission before requesting shipments", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue({
      permissions: ["SHIPMENT_VIEW"],
    } as Awaited<ReturnType<typeof requireEmployeeSession>>);
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    expect((await handleAdminShipping(request(), ["shipments"])).status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it.each([
    ["STALE", "IGNORED_STALE", "Đã bỏ qua sự kiện cũ"],
    ["DUPLICATE", "IGNORED_DUPLICATE", "Đã bỏ qua sự kiện trùng"],
    ["UNKNOWN", "UNMAPPED", "Chưa ánh xạ"],
  ])("normalizes provider tracking result %s without changing shipment state", async (providerResult, expectedResult, label) => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({
      shipment: { ...shipments[0], status: "DELIVERED" },
      tracking_events: [{ id: "fixture-event", mapping_result: providerResult, mapped_status: "IN_TRANSIT" }],
    })));
    const response = await handleAdminShipping(request(), ["shipments", shipments[0].shipment_id]);
    expect(response.status).toBe(200);
    expect(await response.json()).toMatchObject({
      status: "DELIVERED",
      trackingEvents: [{ mappingResult: expectedResult, mappingResultLabel: label }],
    });
  });
});
