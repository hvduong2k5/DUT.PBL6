import type { NextRequest } from "next/server";
import { gateway } from "@/features/reviews/gateway";

async function route(request: NextRequest, context: {params: Promise<{path:string[]}>}){
  return gateway(request,(await context.params).path,false);
}
export {route as GET,route as POST};
