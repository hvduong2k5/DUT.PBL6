import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
const auth = vi.hoisted(() => { vi.resetModules(); return { permissions: [] as string[] }; });
vi.mock("@/components/auth/employee-session-provider", () => ({ useEmployeeSession: () => ({ session: { employee: { employeeId: "77777777-7777-4777-8777-777777777777" } }, hasPermission: (p: string) => auth.permissions.includes(p) }) }));
vi.mock("next/navigation", () => ({ notFound: () => { throw new Error("NOT_FOUND"); } }));
import Page from "@/app/admin/work/warehouse/returns/page";
import { ReturnExaminationLink, ReturnWarehouseReturns } from "./workbench";

afterEach(() => { auth.permissions = []; vi.unstubAllEnvs(); });
describe("independent inspection workbench gates and view-only presentation", () => {
  it("hides both capabilities by default and opens inspection without receiving permission", () => {
    vi.stubEnv("ADMIN_RETURN_GOODS_ENABLED", "false"); vi.stubEnv("ADMIN_RETURN_EXAMINATIONS_ENABLED", "false"); expect(() => Page()).toThrow("NOT_FOUND");
    vi.stubEnv("ADMIN_RETURN_EXAMINATIONS_ENABLED", "true"); auth.permissions = ["RETURN_GOODS_INSPECTION_VIEW"];
    const html = renderToStaticMarkup(Page()); expect(html).toContain("Kiểm nhận hàng hoàn tại kho"); expect(html).toContain("Chỉ xem"); expect(html).not.toContain("Xác nhận nhận hàng"); expect(html).not.toContain("Ghi nhận kiểm nhận — giữ cách ly");
    expect(renderToStaticMarkup(<ReturnExaminationLink />)).toContain("returns#examination");
  });
  it("does not infer inspection authority from receiving, Care grants or role names", () => {
    auth.permissions = ["RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE", "RETURN_CASE_REVIEW", "ROLE_ADMIN"];
    const html = renderToStaticMarkup(<ReturnWarehouseReturns receiving examinations />); expect(html).toContain("Nhận hàng hoàn tại kho"); expect(html).not.toContain("Kiểm nhận hàng hoàn tại kho");
    expect(renderToStaticMarkup(<ReturnExaminationLink />)).toBe("");
    auth.permissions = ["RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"];
    expect(renderToStaticMarkup(<ReturnWarehouseReturns receiving examinations />)).not.toContain("Nhận hàng hoàn tại kho");
  });
});
