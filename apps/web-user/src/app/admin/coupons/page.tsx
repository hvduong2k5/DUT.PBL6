import type { Metadata } from "next";
import { GlobalPermissionGate } from "@/features/employee/shared/global-permission-gate";
import { CouponWorkspace } from "@/features/employee/coupons/coupon-workspace";

export const metadata: Metadata = { title: "Mã giảm giá" };
export default function CouponsPage() {
  return <GlobalPermissionGate permission="PROMOTION_VIEW"><CouponWorkspace /></GlobalPermissionGate>;
}
