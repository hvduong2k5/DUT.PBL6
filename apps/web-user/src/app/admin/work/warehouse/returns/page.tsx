import { notFound } from "next/navigation";
import { EmployeePermissionGate } from "@/components/auth/employee-permission-gate";
import { ReturnGoodsWorkbench } from "@/features/employee/return-goods/workbench";

export default function ReturnGoodsPage() {
  if (process.env.ADMIN_RETURN_GOODS_ENABLED !== "true") notFound();
  return <EmployeePermissionGate permission="RETURN_GOODS_VIEW"><ReturnGoodsWorkbench /></EmployeePermissionGate>;
}
