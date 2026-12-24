import { NextRequest, NextResponse } from "next/server";
import { withCustomerAuth } from "@/lib/auth/customer-auth";
import { authorizeCustomerCapability, CustomerAccessError } from "@/lib/auth/customer-access-server";
import { requireEmployeeSession, EmployeeAuthorizationError } from "@/features/employee/auth/server";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { readBoundedText } from "@/lib/server/read-bounded-text";

const uuid = /^[a-f\d]{8}-(?:[a-f\d]{4}-){3}[a-f\d]{12}$/i;
const roles = ["REVIEW_VIEW","REVIEW_REPLY","REVIEW_MODERATE","REVIEW_PHOTO_MODERATE","TICKET_QUEUE_VIEW","TICKET_CLAIM"] as const;
const noStore = {"Cache-Control":"private, no-store","X-Content-Type-Options":"nosniff"};
const fail=(status:number)=>NextResponse.json({code: status===401?"UNAUTHENTICATED":status===403?"FORBIDDEN":"REVIEW_UNAVAILABLE",message:"Không thể xử lý đánh giá.",requestId:crypto.randomUUID(),errors:[]},{status,headers:noStore});

export async function gateway(req:NextRequest, path:string[], admin:boolean) {
  if(process.env.REVIEWS_ENABLED!=="true")return fail(404);
  const [kind,id]=path;
  const write=req.method==="POST";
  const photo=kind==="photos";
  const detail=path.length===2 && uuid.test(id);
  if(write){
    if(!hasTrustedOrigin(req))return fail(403);
    if(path.length!==1||!(admin?["actions","tickets"].includes(kind):["edits","uploads","submissions"].includes(kind)))return fail(404);
  }else if(!(detail&&(photo||!admin&&["products","orders"].includes(kind))||path.length===1&&(admin?["inbox","trends"].includes(kind):kind==="ratings")))return fail(404);
  const query=req.nextUrl.searchParams;
  for(const [k,v] of query)if(!(admin?["page","sku","filter","period"]:kind==="ratings"?["ids"]:["page","sku","slug","rating","photos","topic"]).includes(k)||query.getAll(k).length!==1||v.length>(kind==="ratings"?2220:140))return fail(400);
  const token=process.env.REVIEW_GATEWAY_TOKEN;
  const base=process.env.REVIEW_SERVICE_URL;
  if(!token||token.length<32||!base)return fail(503);
  const headers=new Headers({"X-Internal-Token":token});
  async function send(){
    let body:string|undefined;
    if(write){
      const key=req.headers.get("Idempotency-Key")??"";
      if(!/^[A-Za-z0-9_.:-]{16,128}$/.test(key))return fail(400);
      headers.set("Idempotency-Key",key);
      headers.set("Content-Type","application/json");
      try{body=await readBoundedText(req.body,16384)}catch{return fail(413)}
    }
    const res=await fetch(base+(admin?"/api/admin":"/api")+"/reviews/"+path.join("/")+req.nextUrl.search,{
      method:req.method,headers,body,cache:"no-store",redirect:"error",signal:AbortSignal.timeout(55000)
    });
    if(photo&&res.ok)return new Response(res.body,{headers:{...noStore,"Content-Type":"image/jpeg"}});
    const value=await res.json();
    return NextResponse.json(value,{status:res.status,headers:noStore});
  }
  try{
    if(admin){
      const session=await requireEmployeeSession(req);
      const grants=roles.filter(role=>session.permissions.includes(role)&&session.permissionGrants?.some(g=>g.permissionCode===role&&g.scopeType==="GLOBAL"&&!g.scopeId));
      if(!grants.includes("REVIEW_VIEW"))return fail(403);
      headers.set("X-User-ID",session.employee.employeeId);
      headers.set("X-Permissions",grants.join(","));
      return await send();
    }
    if(!write&&(photo||kind==="products"||kind==="ratings"))return await send();
    return await withCustomerAuth(req,async credential=>{
      const {session}=await authorizeCustomerCapability(credential,"REVIEW_CREATE");
      headers.set("X-User-ID",session.principal.principalId);
      headers.set("X-Permissions","REVIEW_CREATE");
      return send();
    });
  }catch(e){return fail(e instanceof CustomerAccessError||e instanceof EmployeeAuthorizationError?e.status:503)}
}
