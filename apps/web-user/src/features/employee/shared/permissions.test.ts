import { describe, expect, it } from "vitest";
import { canViewSupplyAnalytics, hasGlobalPermission } from "./permissions";
import type { EmployeeSession } from "@/features/employee/auth/types";

function session(permissions: string[], grants?: unknown) {
  return {
    permissions,
    ...(grants ? { permissionGrants: grants } : {})
  } as unknown as Pick<EmployeeSession, "permissions" | "permissionGrants">;
}

describe("canViewSupplyAnalytics", () => {
  it("accepts a GLOBAL ANALYTICS_SUPPLY_VIEW grant on its own", () => {
    expect(canViewSupplyAnalytics(session(
      ["ANALYTICS_SUPPLY_VIEW"],
      [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "GLOBAL", scopeId: null }]
    ))).toBe(true);
  });

  it("rejects a scoped ANALYTICS_SUPPLY_VIEW grant without the inventory pair", () => {
    expect(canViewSupplyAnalytics(session(
      ["ANALYTICS_SUPPLY_VIEW"],
      [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "WAREHOUSE", scopeId: "WH-1" }]
    ))).toBe(false);
  });

  it("keeps accepting the legacy inventory pair", () => {
    expect(canViewSupplyAnalytics(session(["INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"]))).toBe(true);
    expect(canViewSupplyAnalytics(session(
      ["ANALYTICS_SUPPLY_VIEW", "INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"],
      [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "WAREHOUSE", scopeId: "WH-1" }]
    ))).toBe(true);
  });

  it("rejects half of the pair and unrelated permissions", () => {
    expect(canViewSupplyAnalytics(session(["INVENTORY_MANAGEMENT_VIEW"]))).toBe(false);
    expect(canViewSupplyAnalytics(session(["BATCH_VIEW"]))).toBe(false);
    expect(canViewSupplyAnalytics(session(["ORDER_VIEW"]))).toBe(false);
    expect(canViewSupplyAnalytics(session([]))).toBe(false);
  });

  it("falls back to the permission list for legacy sessions without grant detail", () => {
    expect(hasGlobalPermission(session(["ANALYTICS_SUPPLY_VIEW"]), "ANALYTICS_SUPPLY_VIEW")).toBe(true);
    expect(canViewSupplyAnalytics(session(["ANALYTICS_SUPPLY_VIEW"]))).toBe(true);
  });
});
