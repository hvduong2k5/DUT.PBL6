import { describe, expect, it, vi } from "vitest";
import { EMPLOYEE_NAVIGATION } from "./navigation";

vi.mock("next/navigation", () => ({
  redirect: (url: string) => { throw new Error(`REDIRECT:${url}`); }
}));

describe("employee navigation", () => {
  it("puts the overview group first in the sidebar", () => {
    expect(EMPLOYEE_NAVIGATION[0]).toEqual({
      group: "Tổng quan",
      items: [
        { href: "/admin", label: "Bảng điều khiển", icon: "⌂" },
        { href: "/admin/analytics", label: "Báo cáo & điều hành", icon: "▤", permission: "BATCH_VIEW" }
      ]
    });
  });

  it("has a single returns entry and no duplicate hrefs", () => {
    const items = EMPLOYEE_NAVIGATION.flatMap((section) => section.items);
    const returns = items.filter((item) => item.href.includes("returns"));
    expect(returns).toEqual([
      { href: "/admin/care/returns", label: "Đổi trả và hoàn tiền", icon: "↩", permission: "RETURN_CASE_VIEW" }
    ]);
    expect(new Set(items.map((item) => item.href)).size).toBe(items.length);
  });

  it("redirects the legacy /admin/returns route, preserving the query", async () => {
    const { default: LegacyReturnsPage } = await import("@/app/admin/returns/page");
    await expect(LegacyReturnsPage({ searchParams: Promise.resolve({}) }))
      .rejects.toThrow("REDIRECT:/admin/care/returns");
    await expect(LegacyReturnsPage({ searchParams: Promise.resolve({ order: "DH-1", tag: ["a", "b"] }) }))
      .rejects.toThrow("REDIRECT:/admin/care/returns?order=DH-1&tag=a&tag=b");
  });
});
