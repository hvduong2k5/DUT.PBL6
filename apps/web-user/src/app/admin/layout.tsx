import type { ReactNode } from "react";
import { connection } from "next/server";
import { EmployeeAccessBoundary } from "@/components/auth/employee-access-boundary";
import { EmployeeSessionProvider } from "@/components/auth/employee-session-provider";
import { EmployeeShell } from "@/components/layout/employee-shell";
import "@/styles/employee.css";
import "@/styles/heritage-admin.css";

export default async function EmployeeLayout({ children }: { children: ReactNode }) {
  await connection();
  return <EmployeeAccessBoundary><EmployeeSessionProvider><EmployeeShell auditEnabled={process.env.ADMIN_AUDIT_ENABLED === "true"} companyEnabled={process.env.SHIPPING_COMPANY_BFF_ENABLED === "true"} receivingEnabled={process.env.ADMIN_RETURN_GOODS_ENABLED === "true"} analyticsEnabled={!!process.env.ANALYTICS_ADMIN_UPSTREAM_URL} fulfillmentEnabled procurementEnabled={process.env.ADMIN_PROCUREMENT_ENABLED === "true"} careReturnsEnabled={process.env.ADMIN_CARE_RETURNS_ENABLED === "true"}>{children}</EmployeeShell></EmployeeSessionProvider></EmployeeAccessBoundary>;
}
