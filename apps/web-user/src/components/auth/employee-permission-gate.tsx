"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEmployeeSession } from "./employee-session-provider";
import type { EmployeePermission } from "@/features/employee/auth/types";

export function EmployeePermissionGate({ permission, children, global = false }: { permission: EmployeePermission; global?: boolean; children: ReactNode }) {
  const { employee, hasPermission } = useEmployeeSession();
  const inScope = !global || employee.permissionGrants?.some(
    (grant) => grant.permissionCode === permission && grant.scopeType === "GLOBAL" && !grant.scopeId,
  );
  if (inScope && hasPermission(permission)) return children;

  return <main className="admin-state" role="alert">
    <span>!</span>
    <h1>Không đủ quyền truy cập</h1>
    <p>Tài khoản hiện tại chưa có quyền <strong>{permission}</strong>{global ? " trên toàn hệ thống" : ""}.</p>
    <Link className="admin-primary-button" href="/admin">Về bảng điều khiển</Link>
  </main>;
}
