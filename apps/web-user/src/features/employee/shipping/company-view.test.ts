import { describe, expect, it } from "vitest";
import type { EmployeeAccessDetail, EmployeeAccessSummary } from "../access/types";
import type { ShipmentSummary } from "./types";
import {
  beforeHandover,
  driverChoices,
  employeeName,
  internalShipments,
  localTime,
  publicError,
  readable,
  verifyDriver,
} from "./company-view";

const id = "6ac78c03-f645-47bb-812c-80d37cb7b30c";
const driver = {
  accountId: id,
  status: "ACTIVE",
  accessState: "ENABLED",
  displayName: "Ngọc Mai",
  employeeCode: "NV09",
  effectivePermissionCodes: ["SHIPMENT_EXECUTE"],
} as EmployeeAccessSummary;

describe("internal dispatch presentation", () => {
  it("filters other carriers and COD and keeps handed-over records read-only", () => {
    const shipment = {
      providerCode: "INTERNAL",
      codAmountVnd: 0,
      shipmentId: id,
      status: "DELIVERED",
      updatedAt: "2026-12-01",
    } as ShipmentSummary;
    const rows = internalShipments([
      shipment,
      { ...shipment, status: "CREATED" },
      { ...shipment, codAmountVnd: 40000 },
      { ...shipment, providerCode: "GHN" },
      { ...shipment, shipmentId: "broken" },
    ]);
    expect(rows.map((row) => row.status)).toEqual(["CREATED", "DELIVERED"]);
    expect(rows.map((row) => beforeHandover(row.status))).toEqual([true, false]);
    expect(beforeHandover("READY_FOR_HANDOVER")).toBe(true);
    expect(beforeHandover("HANDED_OVER")).toBe(false);
  });
  it("excludes the assigned driver and accounts that cannot execute trips", () => {
    expect(driverChoices([driver], id)).toEqual([]);
    expect(
      driverChoices([
        driver,
        { ...driver, status: "DISABLED" },
        { ...driver, accessState: "NO_ACTIVE_ROLE" },
        { ...driver, effectivePermissionCodes: ["SHIPMENT_ASSIGN"] },
      ]),
    ).toEqual([{ id, label: "Ngọc Mai · NV09" }]);
  });
  it("requires current employee identity, active status and global scope at submit time", () => {
    const detail = {
      ...driver,
      effectivePermissions: [{ permissionCode: "SHIPMENT_EXECUTE", scopeLabels: ["Toàn hệ thống"] }],
    } as EmployeeAccessDetail;
    expect(verifyDriver(detail, id)).toBe(true);
    expect(verifyDriver(detail, "another-account")).toBe(false);
    expect(verifyDriver({ ...detail, status: "LOCKED" }, id)).toBe(false);
    expect(verifyDriver({ ...detail, effectivePermissions: [] }, id)).toBe(false);
    detail.effectivePermissions[0].scopeLabels = ["Kho Huế"];
    expect(verifyDriver(detail, id)).toBe(false);
  });
  it("keeps identifiers, login fallback and upstream errors out of display text", () => {
    expect(readable("Giao ca chiều " + id)).toBe("Giao ca chiều");
    expect(employeeName({ ...driver, displayName: "test@example.org" })).toBe("NV09");
    expect(employeeName()).toBe("Nhân viên nội bộ");
    expect(publicError({ status: 409, message: id }, "")).toContain("tải lại");
    expect(publicError(new Error(id), "Hãy thử lại")).toBe("Hãy thử lại");
    expect(localTime("2026-12-01T02:05:00Z")).toContain("09:05");
  });
});
