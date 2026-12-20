import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnWorkspace } from "@/features/care-returns/workspace";

export default async function CareReturnPage({ params }: { params: Promise<{ caseId: string }> }) {
  await connection();
  const { caseId } = await params;
  if (process.env.CARE_RETURNS_ENABLED !== "true" || !/^(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u.test(caseId)) notFound();
  return <><SiteHeader /><CustomerReturnWorkspace caseId={caseId} /><SiteFooter /></>;
}
