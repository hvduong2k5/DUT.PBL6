"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { canViewSupplyAnalytics } from "@/features/employee/shared/permissions";

/**
 * Supply analytics page gate: ANALYTICS_SUPPLY_VIEW#GLOBAL (the backend
 * scoped-mode grant) or the legacy INVENTORY_MANAGEMENT_VIEW + BATCH_VIEW
 * pair. Mirrors the BFF route check in app/api/admin/analytics.
 */
export function AnalyticsPermissionGate({ children }: { children: ReactNode }) {
  const { session } = useEmployeeSession();
  if (canViewSupplyAnalytics(session)) return children;

  return <main className="admin-state" role="alert">
    <span>!</span>
    <h1>Không đủ quyền truy cập</h1>
    <p>Tài khoản nhân viên hiện tại cần permission <strong>ANALYTICS_SUPPLY_VIEW</strong> với phạm vi <strong>GLOBAL</strong>, hoặc cả hai permission <strong>INVENTORY_MANAGEMENT_VIEW</strong> và <strong>BATCH_VIEW</strong>.</p>
    <Link className="admin-primary-button" href="/admin">Về bảng điều khiển</Link>
  </main>;
}
