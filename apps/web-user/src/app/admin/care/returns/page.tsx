import type { Metadata } from "next";
import { afterActor } from "@/features/after-sales/server";
import { AfterSales, type Query } from "@/features/after-sales/workspace";
import { connection } from "next/server";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { StaffReturnWorkspace } from "@/features/employee/care-returns/workspace";
import { IntakeCancellationPanel } from "@/features/employee/care-returns/intake";
import { PickupRecoveryPanel } from "@/features/employee/care-returns/pickup";
import { InspectionRegistrationPanel } from "@/features/employee/care-returns/inspection";
import { CustodyPanel } from "@/features/employee/care-returns/custody";
import { ExaminationPanel } from "@/features/employee/care-returns/examination";
import { DisposalPanel } from "@/features/employee/care-returns/disposal";
import { RefundPanel } from "@/features/employee/care-returns/refund";

export const metadata: Metadata = { title: "Đổi trả và hoàn tiền" };

// Single returns route: QA after-sales actors get their flow, staff get the
// care case workspace and its panels (single "Đổi trả và hoàn tiền" entry).
// The legacy overview called a dead admin/returns backend and was removed.
export default async function CareReturnsPage({searchParams}:{searchParams:Promise<Query>}) {
  await connection();
  const actor=await afterActor();
  if(actor?.staff) return <AfterSales actor={actor} query={await searchParams}/>;
  const careEnabled = process.env.ADMIN_CARE_RETURNS_ENABLED === "true";
  return <EmployeePermissionGate permission="RETURN_CASE_VIEW">{careEnabled ? <div className="warehouse-returns-page"><StaffReturnWorkspace />{process.env.ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED === "true" && <IntakeCancellationPanel />}{process.env.ADMIN_CARE_PICKUP_RECOVERY_ENABLED === "true" && <PickupRecoveryPanel />}{process.env.ADMIN_CARE_INSPECTION_REQUESTS_ENABLED === "true" && <InspectionRegistrationPanel />}{process.env.ADMIN_CARE_CUSTODY_READ_ENABLED === "true" && <CustodyPanel />}{process.env.ADMIN_CARE_EXAMINATION_READ_ENABLED === "true" && <ExaminationPanel />}{process.env.ADMIN_CARE_DISPOSAL_READ_ENABLED === "true" && <DisposalPanel />}{process.env.ADMIN_CARE_REFUND_READ_ENABLED === "true" && <RefundPanel />}</div> : <p role="alert">Tính năng đổi trả Care chưa được bật trên môi trường này (ADMIN_CARE_RETURNS_ENABLED).</p>}</EmployeePermissionGate>;
}
