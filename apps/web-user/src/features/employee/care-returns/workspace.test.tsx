import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
const permissions = vi.hoisted(() => new Set<string>());
vi.mock("@/components/auth/employee-session-provider", () => ({useEmployeeSession: () => ({hasPermission: (value: string) => permissions.has(value)})}));
import { ReturnEditor, StaffReturnWorkspace } from "./workspace";
import { returnFixture } from "./fixture";
function render(status = "REVIEWING") { return renderToStaticMarkup(<ReturnEditor detail={{...returnFixture, status}} onLock={() => {}} onReload={() => {}} onSaved={() => {}} />); }
describe("staff Care Return workspace", () => {
  it("includes a read-only shipment panel for the persisted reference", () => {
    permissions.clear(); permissions.add("RETURN_CASE_VIEW");
    const html = renderToStaticMarkup(<ReturnEditor detail={{...returnFixture, status: "IN_FULFILLMENT", reverse_shipment_id: returnFixture.case_id}} onLock={() => {}} onReload={() => {}} onSaved={() => {}} />);
    expect(html).toMatch(/<button type="button" class="admin-secondary-button"[^>]*>Tải trạng thái chuyến hoàn<\/button>/);
    expect(html).toContain("không xác nhận đã lấy hàng");
    expect(html).not.toContain("Ghi quyết định");
    expect(html).not.toContain("Tạo lại chuyến");
  });
  it("shows a confirmed closure only for rejected cases and review-capable staff", () => {
    permissions.clear(); permissions.add("RETURN_CASE_REVIEW");
    const html = render("REJECTED");
    expect(html).toContain("Đóng hồ sơ đã từ chối");
    expect(html).toContain("Tôi đã kiểm tra quyết định từ chối");
    expect(html).toMatch(/<button class="admin-primary-button" disabled="">Đóng hồ sơ đã từ chối/);
    expect(html).not.toContain("Ghi quyết định");
    for (const status of ["REQUESTED", "APPROVED", "PARTIALLY_APPROVED", "IN_FULFILLMENT", "COMPLETED", "CLOSED"]) expect(render(status)).not.toContain("Đóng hồ sơ đã từ chối");
    permissions.clear(); permissions.add("RETURN_CASE_DECIDE");
    expect(render("REJECTED")).not.toContain("Đóng hồ sơ đã từ chối");
    permissions.clear(); permissions.add("RETURN_CASE_VIEW");
    expect(render("REJECTED")).not.toContain("Đóng hồ sơ đã từ chối");
  });
  it("renders initial loading without inventing refund controls", () => {
    const html = renderToStaticMarkup(<StaffReturnWorkspace />);
    expect(html).toContain("Đang tải hồ sơ"); expect(html).toContain("không phải màn hình thực thi hoàn tiền"); expect(html).not.toContain("refundAccountNumber");
  });
  it("keeps view-only staff read-only", () => {
    permissions.clear(); permissions.add("RETURN_CASE_VIEW");
    const html = render(); expect(html).not.toContain("Ghi quyết định"); expect(html).not.toContain("Yêu cầu khách bổ sung"); expect(html).toContain("Cần quyền xem bằng chứng đổi trả");
  });
  it("shows review and decision controls independently", () => {
    permissions.clear(); permissions.add("RETURN_CASE_REVIEW"); expect(render()).toContain("Yêu cầu khách bổ sung"); expect(render()).not.toContain("Ghi quyết định"); expect(render("REQUESTED")).toContain("Bắt đầu duyệt");
    permissions.clear(); permissions.add("RETURN_CASE_DECIDE"); const html = render(); expect(html).toContain("Ghi quyết định"); expect(html).not.toContain("Yêu cầu khách bổ sung"); expect(html).toContain("quyền ngoại lệ riêng"); expect(render("APPROVED")).not.toContain("Ghi quyết định");
  });
});
