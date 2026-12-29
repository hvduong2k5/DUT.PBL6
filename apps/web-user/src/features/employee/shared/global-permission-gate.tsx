"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { hasGlobalPermission } from "./permissions";

/** Gate for workspaces whose backend requires a GLOBAL permission grant. */
export function GlobalPermissionGate({ permission, children }: { permission: string; children: ReactNode }) {
  const { session } = useEmployeeSession();
  if (hasGlobalPermission(session, permission)) return children;

  return <main className="admin-state" role="alert">
    <span>!</span>
    <h1>Không đủ quyền truy cập</h1>
    <p>Tài khoản nhân viên hiện tại cần permission <strong>{permission}</strong> với phạm vi <strong>GLOBAL</strong>.</p>
    <Link className="admin-primary-button" href="/admin">Về bảng điều khiển</Link>
  </main>;
}
