import { connection } from "next/server";
import Link from "next/link";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnWorkspace } from "@/features/care-returns/workspace";

export default async function CareReturnsPage() {
  await connection();
  if (process.env.CARE_RETURNS_ENABLED !== "true") notFound();
  const create = ["CARE_RETURN_CREATE_FORM_ENABLED", "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_OPTIONS_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED"].every(flag => process.env[flag] === "true");
  return <><SiteHeader />{create && <nav><Link href="/care/returns/create">Tạo yêu cầu trả hàng mới</Link></nav>}{process.env.CARE_RETURN_OPTIONS_ENABLED === "true" && <nav><Link href="/care/returns/prepare">Chuẩn bị yêu cầu trả hàng (chỉ tra cứu)</Link></nav>}{process.env.CARE_RETURN_INTAKE_HISTORY_ENABLED === "true" && <nav><Link href="/care/returns/intakes">Tra cứu yêu cầu cục bộ (không retry)</Link></nav>}<CustomerReturnWorkspace /><SiteFooter /></>;
}
