"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { auditAccess } from "./access";

export function AuditAccessGate({ children }: { children: ReactNode }) {
  const { session } = useEmployeeSession();
  if (auditAccess(session) === "global") return children;

  return <main className="admin-state" role="alert">
    <span>!</span>
    <h1>Không đủ quyền truy cập nhật ký kiểm toán</h1>
    <p>Cần permission <strong>AUDIT_VIEW</strong> với phạm vi <strong>GLOBAL</strong>. Grant theo kho không mở được toàn bộ nhật ký.</p>
    <Link className="admin-primary-button" href="/admin">Về bảng điều khiển</Link>
  </main>;
}
