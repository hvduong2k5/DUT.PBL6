import type { NextRequest } from "next/server";
import { handleAudit } from "@/features/employee/audit/server/handler";

export const dynamic = "force-dynamic";

async function route(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  return handleAudit(request, (await context.params).path);
}

// The handler allowlists GET only; every other method must answer 404 rather
// than a generic 405, so each verb is routed through the same parser.
export { route as GET, route as POST, route as PUT, route as PATCH, route as DELETE };
