import { careReturnCreateEnabled } from "@/lib/support/care-rollout";
import { orderHint } from "@/lib/support/order-help";
import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnCreate } from "@/features/care-returns/create";

export default async function ReturnCreatePage({ searchParams }: { searchParams: Promise<{ orderId?: string | string[] }> }) {
  await connection();
  if (!careReturnCreateEnabled()) notFound();
  const orderId = orderHint((await searchParams).orderId);
  return <><SiteHeader /><CustomerReturnCreate key={orderId} initialOrderId={orderId} allowExchange={process.env.CARE_SAME_SKU_EXCHANGE_ENABLED === "true"} /><SiteFooter /></>;
}
