import { NextRequest } from "next/server";
import { handleMediaRequest } from "../media-handler";

export const dynamic = "force-dynamic";

async function route(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  return handleMediaRequest(request, (await context.params).path);
}

export const GET = route;
export const POST = route;
