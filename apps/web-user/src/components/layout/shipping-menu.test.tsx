import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EmployeeShell } from "./employee-shell";
import ShippingPage from "@/app/admin/shipping/page";
import DispatchPage from "@/app/admin/shipping/dispatch/page";

const { useEmployeeSession } = vi.hoisted(() => ({ useEmployeeSession: vi.fn() }));
vi.mock("@/components/auth/employee-session-provider", () => ({ useEmployeeSession }));
vi.mock("next/navigation", () => ({ usePathname: () => "/admin" }));
vi.mock("next/link", () => ({ default: "a" }));
vi.mock("@/features/employee/shipping/shipping-workspace", () => ({ ShippingWorkspace: () => "management-ready" }));
vi.mock("@/features/employee/shipping/company-dispatcher", () => ({ CompanyDispatcher: () => "dispatch-ready" }));

const management = "SHIPMENT_MANAGEMENT_VIEW";
const view = "SHIPMENT_VIEW";
const assign = "SHIPMENT_ASSIGN";

describe("Shipping menu follows the two independent page gates", () => {
  afterEach(() => { vi.unstubAllEnvs(); });

  it.each([
    { enabled: true, scope: "GLOBAL", visible: true },
    { enabled: false, scope: "GLOBAL", visible: false },
    { enabled: true, scope: "WAREHOUSE", visible: false },
  ])("company driver link with enabled=$enabled and scope=$scope", ({ enabled, scope, visible }) => {
    const permissions = ["SHIPMENT_EXECUTE"];
    const permissionGrants = [{ permissionCode: "SHIPMENT_EXECUTE", scopeType: scope, scopeId: scope === "GLOBAL" ? null : "fixture" }];
    const employee = { displayName: "Driver", permissionGrants };
    const session = { employee, permissions, permissionGrants, roles: [] };
    useEmployeeSession.mockReturnValue({ employee, session, hasPermission: (code: string) => permissions.includes(code) });
    const html = renderToStaticMarkup(<EmployeeShell companyEnabled={enabled}>Test</EmployeeShell>);
    expect(html.includes('href="/admin/work/delivery"')).toBe(visible);
  });

  it.each([
    { name: "management only", global: [management, view], enabled: true, list: true, dispatch: false },
    { name: "management without company dispatch", global: [management, view], enabled: false, list: true, dispatch: false },
    { name: "dispatch only", global: [assign], enabled: true, list: false, dispatch: true },
    { name: "both", global: [management, view, assign], enabled: true, list: true, dispatch: true },
    { name: "company feature disabled", global: [management, view, assign], enabled: false, list: true, dispatch: false },
    { name: "scoped viewer and global dispatcher", global: [management, assign], scoped: view, enabled: true, list: false, dispatch: true },
    { name: "global viewer and scoped dispatcher", global: [management, view], scoped: assign, enabled: true, list: true, dispatch: false },
    { name: "missing management capability", global: [view], enabled: true, list: false, dispatch: false },
  ])("$name", ({ global, scoped, enabled, list, dispatch }) => {
    const permissions = scoped ? [...global, scoped] : global;
    const permissionGrants = permissions.map(permissionCode => ({
      permissionCode,
      scopeType: permissionCode === scoped ? "WAREHOUSE" : "GLOBAL",
      scopeId: permissionCode === scoped ? "fixture" : null,
    }));
    const employee = { displayName: "Fixture", permissionGrants };
    const session = { employee, permissions, permissionGrants, roles: [] };
    useEmployeeSession.mockReturnValue({ employee, session, hasPermission: (code: string) => permissions.includes(code) });
    vi.stubEnv("SHIPPING_COMPANY_BFF_ENABLED", String(enabled));
    const html = renderToStaticMarkup(<EmployeeShell companyEnabled={enabled}>Test</EmployeeShell>);
    expect(renderToStaticMarkup(<ShippingPage />).includes("management-ready")).toBe(list);
    expect(renderToStaticMarkup(<DispatchPage />).includes("dispatch-ready")).toBe(dispatch);
    expect(html.includes('href="/admin/shipping"')).toBe(list);
    expect(html.includes('href="/admin/shipping/dispatch"')).toBe(dispatch);
  });
});
