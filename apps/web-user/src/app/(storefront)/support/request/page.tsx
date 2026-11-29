import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { SupportRequestFlow } from "./support-request-flow";
import { CustomerTicketWorkspace } from "@/features/support/customer-ticket-workspace";

export const metadata: Metadata = { title: "Gửi yêu cầu hỗ trợ", description: "Gửi câu hỏi và nhận mã Ticket chăm sóc khách hàng Gói Huế." };

export default function SupportRequestPage() {
  return <><SiteHeader /><Suspense fallback={null}>{process.env.CUSTOMER_SUPPORT_API_MODE === "mock" && process.env.NODE_ENV !== "production" ? <SupportRequestFlow /> : <CustomerTicketWorkspace create />}</Suspense><SiteFooter /></>;
}
