import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
const permissions = vi.hoisted(() => new Set<string>());
vi.mock("@/components/auth/employee-session-provider", () => ({ useEmployeeSession: () => ({ hasPermission: (value: string) => permissions.has(value) }) }));
import { PickupRecoveryPanel, PickupSnapshot } from "./pickup";
import type { PickupStatus } from "./pickup-model";
const value: PickupStatus = { case_id: "11111111-1111-4111-8111-111111111111", decision_id: "22222222-2222-4222-8222-222222222222", status: "PENDING", revision: 4, attempts: 1, next_attempt_at: "2026-12-03T00:00:00Z" };
describe("pickup workbench rendering", () => {
  it("denies missing view and renders a read-only lookup for view-only staff", () => {
    permissions.clear(); expect(renderToStaticMarkup(<PickupRecoveryPanel />)).toContain("Không đủ quyền");
    permissions.add("RETURN_CASE_VIEW"); const html = renderToStaticMarkup(<PickupRecoveryPanel />);
    expect(html).toContain("Tra cứu / tải lại chuyến lấy hàng"); expect(html).toContain("Chỉ xem"); expect(html).not.toContain("Xác nhận gửi lại yêu cầu lấy hàng theo phiên bản");
  });
  it("never shows retry before a loaded reviewed job and distinguishes creation from receipt", () => {
    permissions.add("RETURN_CASE_VIEW"); permissions.add("RETURN_CASE_DECIDE");
    expect(renderToStaticMarkup(<PickupRecoveryPanel />)).not.toContain("Xác nhận gửi lại yêu cầu lấy hàng theo phiên bản");
    for (const status of ["PENDING", "REVIEW_REQUIRED", "CONFIRMED"] as const) {
      const html = renderToStaticMarkup(<PickupSnapshot value={{ ...value, status }} />);
      expect(html).toContain("không xác nhận đã lấy hàng"); expect(html).not.toContain("<button");
    }
  });
});
