import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnOptions } from "@/features/care-returns/options";

export default async function ReturnPreparationPage() {
  await connection();
  if (process.env.CARE_RETURNS_ENABLED !== "true" || process.env.CARE_RETURN_OPTIONS_ENABLED !== "true") notFound();
  return <><SiteHeader /><CustomerReturnOptions /><SiteFooter /></>;
}
