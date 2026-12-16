import { afterEach, describe, expect, it, vi } from "vitest";
import { customerCoreService } from "./customer-core-service";

const record = { qr_code: "VALID-CODE", product_name: "Fixture", batch_code: "LOT-1", ocop_star: 4,
  ocop_certificate_no: "CERT-1", production_date: "2026-12-01", expiry_date: "2027-12-01",
  workshop_location: "Fixture", artisan_name: null, food_safety_cert: null, raw_materials_origin: "Fixture" };
afterEach(() => vi.unstubAllGlobals());

describe("Public trace response boundary", () => {
  it("accepts a matching record with unpublished optional information", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(record)));
    expect(await customerCoreService.getTraceability("VALID-CODE")).toEqual(record);
  });
  it.each([{}, null, [], { ...record, qr_code: "OTHER-CODE" }, { ...record, product_name: "" },
    { ...record, ocop_star: 0 }, { ...record, ocop_star: 6 }, { ...record, production_date: "2026-02-31" },
    { ...record, expiry_date: "not-a-date" }, { ...record, producer: {} },
    { ...record, process: [] }])("never treats malformed or mismatched data as a verified record", async payload => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(payload)));
    await expect(customerCoreService.getTraceability("VALID-CODE")).rejects.toMatchObject({ status: 502, code: "TRACE_RESPONSE_INVALID" });
  });
  it.each([404, 410, 503])("preserves the provider's HTTP %s state", async status => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ code: "TRACE_FIXTURE", message: "Fixture" }, { status })));
    await expect(customerCoreService.getTraceability("VALID-CODE")).rejects.toMatchObject({ status, code: "TRACE_FIXTURE" });
  });
});
