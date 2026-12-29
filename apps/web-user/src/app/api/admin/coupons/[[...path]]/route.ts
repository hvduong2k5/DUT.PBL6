import type { NextRequest } from "next/server";
import { handleCoupons } from "@/features/employee/coupons/server/handler";

export const dynamic = "force-dynamic";

// Optional catch-all: the list/create call is /api/admin/coupons with no
// further segment, which a required [...path] route never matches.
async function route(request: NextRequest, context: { params: Promise<{ path?: string[] }> }) {
  return handleCoupons(request, (await context.params).path ?? []);
}

// The handler allowlists each method per route; unsupported verbs answer its
// JSON 404 rather than a generic 405.
export { route as GET, route as POST, route as PUT, route as PATCH, route as DELETE };
