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
export default async function CareReturnsPage({searchParams}:{searchParams:Promise<Query>}) {
  await connection();
  const actor=await afterActor();
  if(actor?.staff) return <AfterSales actor={actor} query={await searchParams}/>;
  if (process.env.ADMIN_CARE_RETURNS_ENABLED !== "true") return <main className="admin-state"><h1>Return Care chưa bật</h1><p>Không thay đổi luồng Return cũ hoặc mở thực thi hoàn tiền.</p></main>;
  return <EmployeePermissionGate permission="RETURN_CASE_VIEW"><StaffReturnWorkspace />{process.env.ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED === "true" && <IntakeCancellationPanel />}{process.env.ADMIN_CARE_PICKUP_RECOVERY_ENABLED === "true" && <PickupRecoveryPanel />}{process.env.ADMIN_CARE_INSPECTION_REQUESTS_ENABLED === "true" && <InspectionRegistrationPanel />}{process.env.ADMIN_CARE_CUSTODY_READ_ENABLED === "true" && <CustodyPanel />}{process.env.ADMIN_CARE_EXAMINATION_READ_ENABLED === "true" && <ExaminationPanel />}{process.env.ADMIN_CARE_DISPOSAL_READ_ENABLED === "true" && <DisposalPanel />}{process.env.ADMIN_CARE_REFUND_READ_ENABLED === "true" && <RefundPanel />}</EmployeePermissionGate>;
}
