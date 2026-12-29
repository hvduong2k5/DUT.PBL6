import type { NextRequest } from "next/server";
import { handleStaffCareReturns } from "@/features/employee/care-returns/server";
async function handle(request: NextRequest, context: {params: Promise<{path: string[]}>}) {
  return handleStaffCareReturns(request, (await context.params).path);
}
export { handle as GET, handle as POST };
