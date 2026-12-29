import { notFound } from "next/navigation";
import { ReturnWarehouseReturns } from "@/features/employee/return-examination/workbench";

export default function ReturnGoodsPage() {
  const receiving = process.env.ADMIN_RETURN_GOODS_ENABLED === "true", examinations = process.env.ADMIN_RETURN_EXAMINATIONS_ENABLED === "true";
  const replacements = process.env.CARE_QA_REPLACEMENTS_ENABLED === "true";
  if (!receiving && !examinations && !replacements) notFound();
  return <ReturnWarehouseReturns replacements={replacements} receiving={receiving} examinations={examinations} />;
}
