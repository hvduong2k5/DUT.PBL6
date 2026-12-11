import type { Metadata } from "next";
import { ReturnGoodsLink } from "@/features/employee/return-goods/workbench";
import { ReturnExaminationLink } from "@/features/employee/return-examination/workbench";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { WarehouseWorkbench } from "@/features/employee/inventory/warehouse-workbench";

export const metadata: Metadata = { title: "Warehouse Operations Workbench" };

export default function WarehouseWorkbenchPage() { return <>{process.env.ADMIN_RETURN_GOODS_ENABLED === "true" && <ReturnGoodsLink />}{process.env.ADMIN_RETURN_EXAMINATIONS_ENABLED === "true" && <ReturnExaminationLink />}<EmployeePermissionGate permission="WAREHOUSE_WORKBENCH_VIEW"><WarehouseWorkbench /></EmployeePermissionGate></>; }
