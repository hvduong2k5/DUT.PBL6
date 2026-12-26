import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
vi.mock("@/components/auth/employee-session-provider", () => ({ useEmployeeSession: () => ({ hasPermission: () => true, session: { employee: { employeeId: "staff-1" } } }) }));
import { RefundPanel } from "./refund";
describe("refund panel UI", () => {
  it("uses warehouse step panel and secondary reload button", () => {
    const html = renderToStaticMarkup(<RefundPanel />);
    expect(html).toContain('class="wr-panel"');
    expect(html).toContain('class="wr-lookup"');
    expect(html).toContain('class="wr-field"');
    expect(html).toMatch(/<button type="button" class="admin-secondary-button"[^>]*>Tra cứu \/ tải lại trạng thái hoàn tiền<\/button>/);
  });
});
