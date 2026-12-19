import { notFound } from "next/navigation";
import { ReturnWarehouseReturns } from "@/features/employee/return-examination/workbench";

export default function ReturnGoodsPage() {
  const receiving = process.env.ADMIN_RETURN_GOODS_ENABLED === "true", examinations = process.env.ADMIN_RETURN_EXAMINATIONS_ENABLED === "true";
  if (!receiving && !examinations) notFound();
  return <ReturnWarehouseReturns receiving={receiving} examinations={examinations} />;
}
