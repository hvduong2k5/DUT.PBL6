import { NextRequest } from "next/server";
import { handleReturnExamination, handleReturnGoods } from "@/features/employee/return-goods/server";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ path: string[] }> };
async function handle(request: NextRequest, context: Context) {
  const path = (await context.params).path;
  return path[2] === "examination" ? handleReturnExamination(request, path) : handleReturnGoods(request, path);
}
export async function GET(request: NextRequest, context: Context) { return handle(request, context); }
export async function POST(request: NextRequest, context: Context) { return handle(request, context); }
