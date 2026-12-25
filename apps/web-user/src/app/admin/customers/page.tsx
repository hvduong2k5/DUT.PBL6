import type { Metadata } from "next";
import { GlobalPermissionGate } from "@/features/employee/shared/global-permission-gate";
import { CustomerWorkspace } from "@/features/employee/customers/customer-workspace";

export const metadata: Metadata = { title: "Khách hàng" };
export default function CustomersPage() {
  return <GlobalPermissionGate permission="CUSTOMER_PROFILE_VIEW"><CustomerWorkspace /></GlobalPermissionGate>;
}
