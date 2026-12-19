import { NextRequest } from "next/server";
import { handleCareReturns } from "../handler";

async function proxy(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  return handleCareReturns(request, (await context.params).path);
}
export const GET = proxy;
export const POST = proxy;
