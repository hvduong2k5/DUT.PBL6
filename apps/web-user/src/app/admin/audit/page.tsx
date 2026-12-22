import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";
import { AuditAccessGate } from "@/features/employee/audit/audit-access-gate";
import { AuditListWorkspace } from "@/features/employee/audit/audit-list-workspace";
import "@/features/employee/audit/audit.css";

export const metadata: Metadata = { title: "Nhật ký kiểm toán" };

export default function AuditPage() {
  if (process.env.ADMIN_AUDIT_ENABLED !== "true") notFound();
  return <AuditAccessGate>
    <Suspense fallback={<div className="admin-page"><div className="admin-page-skeleton"><div /><div /><div /></div></div>}>
      <AuditListWorkspace />
    </Suspense>
  </AuditAccessGate>;
}
