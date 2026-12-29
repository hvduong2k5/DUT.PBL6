import { connection } from "next/server";
import { afterActor } from "@/features/after-sales/server";
import { AfterSales } from "@/features/after-sales/workspace";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import type { Metadata } from "next";
import { Suspense } from "react";
import { OrdersFlow } from "./orders-flow";

export const metadata: Metadata = {
  title: "Đơn hàng của tôi",
  description: "Xem lịch sử và trạng thái các đơn hàng thuộc tài khoản Tri Kỷ."
};

export default async function OrdersPage() {
  await connection();
  const actor=await afterActor();
  if(actor && !actor.staff)return <><SiteHeader/><AfterSales actor={actor} list/><SiteFooter/></>;
  return <Suspense fallback={null}><OrdersFlow /></Suspense>;
}
