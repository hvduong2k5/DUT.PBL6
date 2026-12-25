"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";

export function MediaAccessGate({ children }: { children: ReactNode }) {
  const { session } = useEmployeeSession();
  if (session.permissions.includes("CATALOG_MANAGE")) return children;

  return (
    <main className="admin-state" role="alert">
      <span>!</span>
      <h1>Không đủ quyền quản lý tệp media</h1>
      <p>Cần permission <strong>CATALOG_MANAGE</strong> để tải lên, tải xuống và xóa tệp media danh mục/chứng nhận.</p>
      <Link className="admin-primary-button" href="/admin">Về bảng điều khiển</Link>
    </main>
  );
}
