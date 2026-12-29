import { afterActor } from "@/features/after-sales/server";
import { AfterSales, type Query } from "@/features/after-sales/workspace";
import { careReturnCreateEnabled } from "@/lib/support/care-rollout";
import { connection } from "next/server";
import Link from "next/link";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnWorkspace } from "@/features/care-returns/workspace";

export default async function CareReturnsPage({searchParams}:{searchParams:Promise<Query>}) {
  await connection();
  const actor=await afterActor();
  if(actor && !actor.staff) return <><SiteHeader/><AfterSales actor={actor} query={await searchParams}/><SiteFooter/></>;
  if (process.env.CARE_RETURNS_ENABLED !== "true") notFound();
  const create = careReturnCreateEnabled();
  return <><SiteHeader />{create && <nav><Link href="/care/returns/create">Tạo yêu cầu trả hàng mới</Link></nav>}{process.env.CARE_RETURN_OPTIONS_ENABLED === "true" && <nav><Link href="/care/returns/prepare">Chuẩn bị yêu cầu trả hàng (chỉ tra cứu)</Link></nav>}{process.env.CARE_RETURN_INTAKE_HISTORY_ENABLED === "true" && <nav><Link href="/care/returns/intakes">Tra cứu yêu cầu cục bộ (không retry)</Link></nav>}<CustomerReturnWorkspace /><SiteFooter /></>;
}
