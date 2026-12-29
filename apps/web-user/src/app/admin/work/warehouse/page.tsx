import type { Metadata } from "next";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { WarehouseWorkbench } from "@/features/employee/inventory/warehouse-workbench";

export const metadata: Metadata = { title: "Điều hành kho" };

export default function WarehouseWorkbenchPage() {
  return <EmployeePermissionGate permission="WAREHOUSE_WORKBENCH_VIEW">
    <WarehouseWorkbench returnGoodsEnabled={process.env.ADMIN_RETURN_GOODS_ENABLED === "true"} returnExaminationsEnabled={process.env.ADMIN_RETURN_EXAMINATIONS_ENABLED === "true"} />
  </EmployeePermissionGate>;
}
