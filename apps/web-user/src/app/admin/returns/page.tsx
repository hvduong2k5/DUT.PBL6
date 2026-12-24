import { redirect } from "next/navigation";
import type { Metadata } from "next";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ReturnWorkspace } from "@/features/employee/returns/return-workspace";

export const metadata: Metadata = { title: "Quản lý đổi trả và hoàn tiền" };
export default function ReturnPage() {
  if (process.env.ADMIN_CARE_RETURNS_ENABLED === "true") redirect("/admin/care/returns");
  return <EmployeePermissionGate permission="RETURN_CASE_VIEW"><ReturnWorkspace /></EmployeePermissionGate>; }
