import { connection } from "next/server";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { StaffReturnWorkspace } from "@/features/employee/care-returns/workspace";
import { IntakeCancellationPanel } from "@/features/employee/care-returns/intake";
export default async function CareReturnsPage() {
  await connection();
  if (process.env.ADMIN_CARE_RETURNS_ENABLED !== "true") return <main className="admin-state"><h1>Return Care chưa bật</h1><p>Không thay đổi luồng Return cũ hoặc mở thực thi hoàn tiền.</p></main>;
  return <EmployeePermissionGate permission="RETURN_CASE_VIEW"><StaffReturnWorkspace />{process.env.ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED === "true" && <IntakeCancellationPanel />}</EmployeePermissionGate>;
}
