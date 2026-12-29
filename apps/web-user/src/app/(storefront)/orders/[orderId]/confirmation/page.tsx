import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { OrderConfirmationFlow } from "./order-confirmation-flow";

export const metadata: Metadata = { title: "Xác nhận đơn hàng", description: "Xác nhận đơn hàng và theo dõi tình trạng giao hàng." };

export default async function OrderConfirmationPage({ params }: { params: Promise<{ orderId: string }> }) {
  const { orderId } = await params;
  return <><SiteHeader /><Suspense fallback={null}><OrderConfirmationFlow orderId={orderId} /></Suspense><SiteFooter /></>;
}
