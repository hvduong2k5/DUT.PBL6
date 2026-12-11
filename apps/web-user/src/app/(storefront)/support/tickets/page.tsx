import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerTicketWorkspace } from "@/features/support/customer-ticket-workspace";
import { careTicketsEnabled } from "@/lib/support/care-rollout";
import { connection } from "next/server";
import { notFound } from "next/navigation";
export default async function TicketsPage() {
  await connection();
  if (!careTicketsEnabled()) notFound();
  return <><SiteHeader /><CustomerTicketWorkspace /><SiteFooter /></>;
}
