import { afterEach,beforeEach,describe,expect,it,vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import { handleStaffCareReturns } from "./server";
import { handleStaffExamination } from "./examination-server";
import { examinationCase as id,examinationOwner as owner,examinationFixture } from "./examination-fixture";
vi.mock("@/features/employee/auth/server",async()=>{const original=await vi.importActual<typeof import("@/features/employee/auth/server")>("@/features/employee/auth/server");return {...original,requireEmployeeSession:vi.fn()};});
const path=["cases",id,"examination"],url=`http://localhost:3000/api/admin/care-returns/${path.join("/")}`;
const fetcher=vi.fn();
const employee={employee:{employeeId:owner},permissions:["RETURN_CASE_VIEW"]};
function req(suffix="",method="GET"){return new NextRequest(url+suffix,{method,headers:{Cookie:`OMAMA_SESSION=${owner}; private=secret`,Authorization:"Bearer forged","X-User-Id":"spoof"},...(method==="POST"?{body:"{}"}:{})});}
beforeEach(()=>{vi.clearAllMocks();vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED","true");vi.stubEnv("ADMIN_CARE_EXAMINATION_READ_ENABLED","true");vi.stubEnv("WEB_AUTH_MODE","identity-bff");vi.stubEnv("WEB_PUBLIC_URL","http://localhost:3000");vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP","true");vi.stubEnv("IDENTITY_UPSTREAM_URL","http://identity.test/api/v1");vi.mocked(requireEmployeeSession).mockResolvedValue(employee as never);vi.stubGlobal("fetch",fetcher);});
afterEach(()=>{vi.unstubAllGlobals();vi.unstubAllEnvs();});
describe("examination Web boundary",()=>{
  it("uses the trusted OIDC cookie rather than browser authorization",async()=>{
    vi.stubEnv("WEB_AUTH_MODE","oidc");
    fetcher.mockImplementation(async()=>Response.json(examinationFixture()));
    const request=new NextRequest(url,{headers:{Cookie:"oma_access_token=trusted-token; private=secret",Authorization:"Bearer forged"}});
    expect((await handleStaffCareReturns(request,path)).status).toBe(200);
    const headers=fetcher.mock.calls[0][1].headers;
    expect(headers.get("authorization")).toBe("Bearer trusted-token");
    expect(headers.get("cookie")).toBeNull();
  });
  it("requires both gates and rejects query/key/write/suffix without upstream access",async()=>{
    for(const flag of ["ADMIN_CARE_RETURNS_ENABLED","ADMIN_CARE_EXAMINATION_READ_ENABLED"]){vi.stubEnv(flag,"false");expect((await handleStaffCareReturns(req(),path)).status).toBe(404);vi.stubEnv(flag,"true");}
    for(const suffix of ["?warehouse_id=spoof","?page=1"]){expect((await handleStaffCareReturns(req(suffix),path)).status).toBe(400);}
    const keyed=req();keyed.headers.set("Idempotency-Key","forbidden");expect((await handleStaffCareReturns(keyed,path)).status).toBe(400);
    expect((await handleStaffCareReturns(req("","POST"),path)).status).toBe(404);expect((await handleStaffExamination(req(),[...path,"retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({...employee,permissions:[]} as never);expect((await handleStaffCareReturns(req(),path)).status).toBe(403);expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards only trusted cookie and rechecks employee before disclosure",async()=>{
    fetcher.mockImplementation(async()=>Response.json(examinationFixture(),{headers:{"Set-Cookie":"private","Location":"https://trap.test"}}));
    const response=await handleStaffCareReturns(req(),path);expect(response.status).toBe(200);expect(await response.json()).toEqual(examinationFixture());expect(response.headers.get("cache-control")).toBe("no-store");expect(response.headers.get("set-cookie")).toBeNull();expect(response.headers.get("location")).toBeNull();
    const [target,init]=fetcher.mock.calls[0];expect(target).toBe(`http://identity.test/api/v1/admin/care-returns-api/${path.join("/")}`);expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${owner}`);expect(init.redirect).toBe("manual");expect(init.cache).toBe("no-store");expect(init.body).toBeUndefined();
    for(const h of ["authorization","x-user-id","idempotency-key","x-internal-token"])expect(init.headers.get(h)).toBeNull();
    expect(vi.mocked(requireEmployeeSession)).toHaveBeenCalledTimes(2);
    vi.mocked(requireEmployeeSession).mockResolvedValueOnce(employee as never).mockResolvedValueOnce({...employee,employee:{employeeId:id}} as never);
    expect((await handleStaffCareReturns(req(),path)).status).toBe(403);
  });
  it("validates bounded closed responses and sanitizes upstream failures",async()=>{
    const original=examinationFixture();
    for(const bad of [JSON.stringify(original)+"{}",JSON.stringify(original).replace('"data":','"data":null,"data":'),JSON.stringify({...original,data:{...original.data,private:"secret"}})," ".repeat(131073)]){
      fetcher.mockResolvedValue(new Response(bad,{headers:{"Content-Type":"application/json"}}));const result=await handleStaffCareReturns(req(),path);expect(result.status).toBe(502);expect(await result.text()).not.toContain("secret");
    }
    for(const status of [201,202,307,401,403,404,409,429,503]){
      fetcher.mockResolvedValue(Response.json({private:"secret"},{status,headers:{"Retry-After":"3"}}));const result=await handleStaffCareReturns(req(),path);expect(result.status).toBe([201,202,307].includes(status)?502:status);expect(await result.text()).not.toContain("secret");
    }
    fetcher.mockResolvedValue(Response.json(examinationFixture(false)));expect((await handleStaffCareReturns(req(),path)).status).toBe(200);
  });
});
