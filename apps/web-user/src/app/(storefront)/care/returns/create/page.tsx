import { connection } from "next/server";
import { notFound } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { SiteFooter } from "@/components/layout/site-footer";
import { CustomerReturnCreate } from "@/features/care-returns/create";

export default async function ReturnCreatePage() {
  await connection();
  if (["CARE_RETURNS_ENABLED", "CARE_RETURN_OPTIONS_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED", "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_CREATE_FORM_ENABLED"].some(flag => process.env[flag] !== "true")) notFound();
  return <><SiteHeader /><CustomerReturnCreate /><SiteFooter /></>;
}
