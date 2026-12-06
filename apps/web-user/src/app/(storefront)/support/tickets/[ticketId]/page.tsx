import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { SupportTicketFlow } from "./support-ticket-flow";
import { CustomerTicketWorkspace } from "@/features/support/customer-ticket-workspace";
import { careTicketsEnabled } from "@/lib/support/care-rollout";
import { connection } from "next/server";

export const metadata: Metadata = { title: "Chi tiết Ticket hỗ trợ", description: "Theo dõi Ticket và trao đổi cùng Ban Chăm Sóc Tri Kỷ Gói Huế." };

export default async function SupportTicketPage({ params }: { params: Promise<{ ticketId: string }> }) {
  await connection();
  const { ticketId } = await params;
  return <><SiteHeader /><Suspense fallback={null}>{careTicketsEnabled() ? <CustomerTicketWorkspace ticketId={ticketId} /> : <SupportTicketFlow ticketId={ticketId} />}</Suspense><SiteFooter /></>;
}
