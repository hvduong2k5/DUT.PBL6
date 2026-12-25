import type { NextRequest } from "next/server";
import { handleAdminMedia } from "@/features/employee/media/server/handler";

export const dynamic = "force-dynamic";

// The handler allowlists POST direct-upload, GET file/download-url and
// DELETE file; every other verb answers its JSON 404, not a generic 405.
async function route(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  return handleAdminMedia(request, (await context.params).path);
}

export { route as GET, route as POST, route as PUT, route as PATCH, route as DELETE };
