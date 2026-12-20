import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { SupportRequestFlow } from "./support-request-flow";
import { CustomerTicketWorkspace } from "@/features/support/customer-ticket-workspace";
import { careTicketsEnabled } from "@/lib/support/care-rollout";
import { connection } from "next/server";

export const metadata: Metadata = { title: "Gửi yêu cầu hỗ trợ", description: "Gửi câu hỏi và nhận mã Ticket chăm sóc khách hàng Gói Huế." };

export default async function SupportRequestPage() {
  await connection();
  return <><SiteHeader /><Suspense fallback={null}>{careTicketsEnabled() ? <CustomerTicketWorkspace create /> : <SupportRequestFlow />}</Suspense><SiteFooter /></>;
}
