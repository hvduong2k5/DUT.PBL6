import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { SupportRequestFlow } from "./support-request-flow";
import { CustomerTicketWorkspace } from "@/features/support/customer-ticket-workspace";
import { careTicketsEnabled } from "@/lib/support/care-rollout";
import { orderHint } from "@/lib/support/order-help";
import { connection } from "next/server";

export const metadata: Metadata = { title: "Gửi yêu cầu hỗ trợ", description: "Gửi câu hỏi và nhận mã Ticket chăm sóc khách hàng Gói Huế." };

export default async function SupportRequestPage({ searchParams }: {
  searchParams?: Promise<{ orderId?: string | string[]; topic?: string | string[] }>;
} = {}) {
  await connection();
  const query = await searchParams;
  const orderId = orderHint(query?.orderId);
  const refund = Boolean(orderId) && query?.topic === "RETURN_REFUND";
  return <><SiteHeader /><Suspense fallback={null}>{careTicketsEnabled() ? <CustomerTicketWorkspace key={`${orderId}:${refund}`} create initialOrderId={orderId} refund={refund} /> : <SupportRequestFlow />}</Suspense><SiteFooter /></>;
}
