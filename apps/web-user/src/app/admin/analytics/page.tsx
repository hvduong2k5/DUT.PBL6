import { notFound } from "next/navigation";
import { connection } from "next/server";
import { AnalyticsPermissionGate } from "@/features/employee/analytics/analytics-permission-gate";
import { SupplyWorkspace } from "@/features/employee/analytics/supply-workspace";
import { analyticsAdminUpstreamUrl } from "@/lib/upstream";

export default async function SupplyAnalyticsPage() {
  await connection();
  if (!analyticsAdminUpstreamUrl()) notFound();
  return (
    <AnalyticsPermissionGate>
      <SupplyWorkspace initialWarehouse={process.env.ANALYTICS_PILOT_WAREHOUSE ?? ""} />
    </AnalyticsPermissionGate>
  );
}
