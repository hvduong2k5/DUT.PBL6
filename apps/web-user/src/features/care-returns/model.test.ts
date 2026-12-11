import { describe, expect, it } from "vitest";
import { supplementBody, type CareReturnCase } from "./model";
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
