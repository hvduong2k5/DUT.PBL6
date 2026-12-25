import { describe, expect, it } from "vitest";
import { findSupplierIdByCode } from "./operations";

describe("findSupplierIdByCode", () => {
  const rows = [
    { id: "11111111-1111-4111-8111-111111111111", code: "QA234-SUP", status: "SUSPENDED" },
    { id: "22222222-2222-4222-8222-222222222222", code: "SUP-QA-W4-20261202", status: "ACTIVE" },
  ];
  it("maps a supplier code to its internal id", () => {
    expect(findSupplierIdByCode(rows, "SUP-QA-W4-20261202")).toBe("22222222-2222-4222-8222-222222222222");
    expect(findSupplierIdByCode(rows, " sup-qa-w4-20261202 ")).toBe("22222222-2222-4222-8222-222222222222");
  });
  it("returns undefined for unknown codes", () => {
    expect(findSupplierIdByCode(rows, "SUP-UNKNOWN")).toBeUndefined();
  });
});
