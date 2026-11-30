import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
const permissions = vi.hoisted(() => new Set<string>());
vi.mock("@/components/auth/employee-session-provider", () => ({useEmployeeSession: () => ({hasPermission: (value: string) => permissions.has(value)})}));
import { ReturnEditor, StaffReturnWorkspace } from "./workspace";
import { returnFixture } from "./fixture";
function render(status = "REVIEWING") { return renderToStaticMarkup(<ReturnEditor detail={{...returnFixture, status}} onLock={() => {}} onReload={() => {}} onSaved={() => {}} />); }
describe("staff Care Return workspace", () => {
  it("renders initial loading without inventing refund controls", () => {
    const html = renderToStaticMarkup(<StaffReturnWorkspace />);
    expect(html).toContain("Đang tải hồ sơ"); expect(html).toContain("không phải màn hình thực thi hoàn tiền"); expect(html).not.toContain("refundAccountNumber");
  });
  it("keeps view-only staff read-only", () => {
    permissions.clear(); permissions.add("RETURN_CASE_VIEW");
    const html = render(); expect(html).not.toContain("Ghi quyết định"); expect(html).not.toContain("Yêu cầu khách bổ sung"); expect(html).toContain("Mở tệp riêng tư cho nhân viên chưa được triển khai");
  });
  it("shows review and decision controls independently", () => {
    permissions.clear(); permissions.add("RETURN_CASE_REVIEW"); expect(render()).toContain("Yêu cầu khách bổ sung"); expect(render()).not.toContain("Ghi quyết định"); expect(render("REQUESTED")).toContain("Bắt đầu duyệt");
    permissions.clear(); permissions.add("RETURN_CASE_DECIDE"); const html = render(); expect(html).toContain("Ghi quyết định"); expect(html).not.toContain("Yêu cầu khách bổ sung"); expect(html).toContain("quyền ngoại lệ riêng"); expect(render("APPROVED")).not.toContain("Ghi quyết định");
  });
});
