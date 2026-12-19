import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerIntakeHistoryWorkspace } from "@/features/care-returns/intake-history";

export default async function CustomerIntakeHistoryPage() {
  await connection();
  if (process.env.CARE_RETURNS_ENABLED !== "true" || process.env.CARE_RETURN_INTAKE_HISTORY_ENABLED !== "true") notFound();
  return <><SiteHeader /><CustomerIntakeHistoryWorkspace /><SiteFooter /></>;
}
