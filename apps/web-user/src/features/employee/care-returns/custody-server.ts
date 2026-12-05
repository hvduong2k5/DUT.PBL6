import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { caseIdPattern } from "./model";
import { readInspectionJson } from "./inspection-model";
import { parseCustody } from "./custody-model";

function failure(status:number,code:string) {
  return NextResponse.json({code,message:"Chưa đọc được tình trạng nhận hàng. Không suy luận kiểm nhận hoặc hoàn tiền.",requestId:crypto.randomUUID(),errors:[]},{status,headers:{"Cache-Control":"no-store"}});
}
export async function handleStaffCustody(request:NextRequest,path:string[]) {
  if (process.env.ADMIN_CARE_RETURNS_ENABLED!=="true" || process.env.ADMIN_CARE_CUSTODY_READ_ENABLED!=="true") return failure(404,"NOT_FOUND");
  if (path.length!==3 || path[0]!=="cases" || !caseIdPattern.test(path[1]) || path[2]!=="custody" || request.method!=="GET" || request.nextUrl.pathname!==`/api/admin/care-returns/${path.join("/")}`) return failure(404,"NOT_FOUND");
  if (request.url.includes("?")) return failure(400,"INVALID_QUERY");
  try {
    if (request.body) { await request.body.cancel(); return failure(400,"INVALID_ARGUMENT"); }
    const session=await requireEmployeeSession(request);
    if (!session.permissions.includes("RETURN_CASE_VIEW")) return failure(403,"FORBIDDEN");
    const headers=new Headers({Accept:"application/json"});
    if (!applyTrustedAuthorization(headers,request)) return failure(401,"AUTH_REQUIRED");
    const base=(process.env.IDENTITY_UPSTREAM_URL??"http://127.0.0.1:8016/api/v1").replace(/\/$/u,"");
    const response=await fetch(`${base}/admin/care-returns-api/${path.join("/")}`,{method:"GET",headers,redirect:"manual",cache:"no-store",signal:AbortSignal.timeout(12000)});
    if (response.status>=300 && response.status<400) { await response.body?.cancel(); return failure(502,"CARE_INVALID_RESPONSE"); }
    if (!response.ok) {
      await response.body?.cancel();
      const result=failure([400,401,403,404,409,429,503].includes(response.status)?response.status:502,"CARE_UPSTREAM_ERROR");
      const retry=response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After",retry);
      return result;
    }
    try {
      if (response.status!==200) { await response.body?.cancel(); return failure(502,"CARE_INVALID_RESPONSE"); }
      const data=parseCustody(await readInspectionJson(response,16384),path[1]);
      return NextResponse.json({data},{headers:{"Cache-Control":"no-store"}});
    } catch { return failure(502,"CARE_INVALID_RESPONSE"); }
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return failure(cause.status,cause.code);
    return failure(503,"CARE_UPSTREAM_UNAVAILABLE");
  }
}
