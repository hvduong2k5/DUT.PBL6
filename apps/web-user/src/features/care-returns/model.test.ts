import { describe, expect, it } from "vitest";
import { exchangeProgress, refundProgress, supplementBody, type CareReturnCase } from "./model";
const detail = { status: "NEEDS_INFORMATION", revision: 2, evidence_file_ids: [] } as unknown as CareReturnCase;
describe("Care Return supplement form", () => {
  it("binds current revision and sends file IDs, never money or arbitrary URLs", () => {
    expect(supplementBody(detail, "  Proof  ", ["verified-file"])).toEqual({ expected_revision: 2, message: "Proof", fileIds: ["verified-file"] });
  });
  it("rejects empty, oversized, wrong-state and over-limit drafts", () => {
    expect(() => supplementBody(detail, " ", [])).toThrow();
    expect(() => supplementBody(detail, "ế".repeat(1000), [])).toThrow();
    expect(() => supplementBody({ ...detail, status: "APPROVED" }, "Proof", [])).toThrow();
    expect(() => supplementBody({ ...detail, evidence_file_ids: Array(6).fill("old") }, "Proof", ["new"])).toThrow();
    expect(() => supplementBody(detail, "Proof", ["same", "same"])).toThrow();
  });
});

it("only confirms a verified return payment", () => {
  const money = { currency: "VND" as const, amount_minor: 25000 };
  expect(refundProgress()).toBeNull();
  for (const status of ["PENDING_APPROVAL","APPROVED","REQUESTED","PROCESSING","FAILED"] as const)
    expect(refundProgress({ ...money, status })).not.toContain("Đã hoàn tiền");
  expect(refundProgress({ ...money, status: "SUCCEEDED" })).toBe("Đã hoàn tiền · 25.000 ₫");
  expect(refundProgress({ ...money, amount_minor: -1, status: "SUCCEEDED" })).not.toContain("Đã hoàn tiền");
});

it("never treats a warehouse observation as dispatch or payment", () => {
  expect(exchangeProgress({ requested_resolution: "RETURN_AND_REFUND" })).toBeNull();
  const item = { requested_resolution: "EXCHANGE_SAME_SKU" };
  expect(exchangeProgress({ ...item, exchange_status: "INSPECTED" })).toContain("Chưa xác nhận gửi");
  expect(exchangeProgress({ ...item, exchange_status: "REVIEW_REQUIRED" })).toContain("đối chiếu");
});
