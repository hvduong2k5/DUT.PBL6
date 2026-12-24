import type { Metadata } from "next";
import { Suspense } from "react";
import type { PeriodQuery } from "@/features/employee/shared/order-period";
import { OrderSummary } from "@/features/employee/shared/order-summary";
import { EmployeeDashboard } from "@/features/employee/shared/employee-dashboard";

export const metadata: Metadata = { title: "Không gian nhân viên" };

export default async function EmployeeHomePage({ searchParams }: { searchParams: Promise<PeriodQuery> }) {
  const query = await searchParams;
  return <EmployeeDashboard orderSummary={
    <Suspense fallback={<p role="status">Đang tải số liệu đơn hàng…</p>}>
      <OrderSummary query={query} />
    </Suspense>
  } />;
}
