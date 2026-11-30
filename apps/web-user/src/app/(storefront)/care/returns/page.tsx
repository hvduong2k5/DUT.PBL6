import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnWorkspace } from "@/features/care-returns/workspace";

export default async function CareReturnsPage() {
  await connection();
  if (process.env.CARE_RETURNS_ENABLED !== "true") notFound();
  return <><SiteHeader /><CustomerReturnWorkspace /><SiteFooter /></>;
}
