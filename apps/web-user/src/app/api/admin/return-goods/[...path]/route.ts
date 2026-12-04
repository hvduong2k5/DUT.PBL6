import { NextRequest } from "next/server";
import { handleReturnGoods } from "@/features/employee/return-goods/server";

export const dynamic = "force-dynamic";
type Context = { params: Promise<{ path: string[] }> };
export async function GET(request: NextRequest, context: Context) { return handleReturnGoods(request, (await context.params).path); }
export async function POST(request: NextRequest, context: Context) { return handleReturnGoods(request, (await context.params).path); }
