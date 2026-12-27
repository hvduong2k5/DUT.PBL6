import { NextRequest } from "next/server";
import { handleAdminContent } from "@/features/employee/content/server/handler";

export const dynamic = "force-dynamic";

async function route(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  return handleAdminContent(request, (await context.params).path ?? []);
}

export const GET = route;
export const POST = route;
export const PATCH = route;
