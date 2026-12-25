import type { NextRequest } from "next/server";
import { handleCustomers } from "@/features/employee/customers/server/handler";

export const dynamic = "force-dynamic";

// Optional catch-all: the list call is GET /api/admin/customers with no
// further segment, which a required [...path] route never matches.
async function route(request: NextRequest, context: { params: Promise<{ path?: string[] }> }) {
  return handleCustomers(request, (await context.params).path ?? []);
}

// The handler allowlists GET only; every other method must answer its JSON
// 404 rather than a generic 405.
export { route as GET, route as POST, route as PUT, route as PATCH, route as DELETE };
