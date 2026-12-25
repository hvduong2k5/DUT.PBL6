import type { ReactNode } from "react";
import { connection } from "next/server";
import { EmployeeAccessBoundary } from "@/components/auth/employee-access-boundary";
import { EmployeeSessionProvider } from "@/components/auth/employee-session-provider";
import { EmployeeShell } from "@/components/layout/employee-shell";
import { analyticsAdminUpstreamUrl } from "@/lib/upstream";
import "@/styles/employee.css";
import "@/styles/heritage-admin.css";

export default async function EmployeeLayout({ children }: { children: ReactNode }) {
  await connection();
  return <EmployeeAccessBoundary><EmployeeSessionProvider><EmployeeShell analyticsEnabled={!!analyticsAdminUpstreamUrl()} fulfillmentEnabled procurementEnabled={process.env.ADMIN_PROCUREMENT_ENABLED === "true"} careReturnsEnabled={process.env.ADMIN_CARE_RETURNS_ENABLED === "true"}>{children}</EmployeeShell></EmployeeSessionProvider></EmployeeAccessBoundary>;
}
