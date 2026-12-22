import { connection } from "next/server";
import { usesOidc } from "@/lib/auth/oidc-config";
import { careReturnCreateEnabled, careTicketsEnabled } from "@/lib/support/care-rollout";
import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { OrderDetailFlow } from "./order-detail-flow";

export const metadata: Metadata = { title: "Chi tiết đơn hàng", description: "Theo dõi đơn hàng và thông tin giao hàng." };

export default async function OrderDetailPage({ params }: { params: Promise<{ orderId: string }> }) {
  await connection();
  const { orderId } = await params;
  const tickets = careTicketsEnabled();
  const afterSales = careReturnCreateEnabled() ? "intake" : tickets && usesOidc() ? "advice" : "legacy";
  return <><SiteHeader /><Suspense fallback={null}><OrderDetailFlow orderId={orderId} careTickets={tickets} afterSales={afterSales} /></Suspense><SiteFooter /></>;
}
