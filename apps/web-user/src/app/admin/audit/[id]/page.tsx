import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { connection } from "next/server";
import { AuditAccessGate } from "@/features/employee/audit/audit-access-gate";
import { AuditDetailWorkspace } from "@/features/employee/audit/audit-detail-workspace";
import "@/features/employee/audit/audit.css";

export const metadata: Metadata = { title: "Chi tiết sự kiện kiểm toán" };

export default async function AuditDetailPage({ params }: { params: Promise<{ id: string }> }) {
  await connection();
  if (process.env.ADMIN_AUDIT_ENABLED !== "true") notFound();
  const { id } = await params;
  return <AuditAccessGate><AuditDetailWorkspace eventId={id} /></AuditAccessGate>;
}
