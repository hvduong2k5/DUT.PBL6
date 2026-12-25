import { notFound } from "next/navigation";
import { connection } from "next/server";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { SupplyWorkspace } from "@/features/employee/analytics/supply-workspace";
import { analyticsAdminUpstreamUrl } from "@/lib/upstream";

export default async function SupplyAnalyticsPage() {
  await connection();
  if (!analyticsAdminUpstreamUrl()) notFound();
  return (
    <EmployeePermissionGate permission="INVENTORY_MANAGEMENT_VIEW">
      <EmployeePermissionGate permission="BATCH_VIEW">
        <SupplyWorkspace initialWarehouse={process.env.ANALYTICS_PILOT_WAREHOUSE ?? ""} />
      </EmployeePermissionGate>
    </EmployeePermissionGate>
  );
}
