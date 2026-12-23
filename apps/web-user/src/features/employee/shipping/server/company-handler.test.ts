import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { handleCompanyShipping } from "./company-handler";
const id="aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
function request(method="GET",body?:string,origin="http://localhost:3000"){
  return new NextRequest("http://localhost:3000/api/admin/shipping/company/shipments",{method,headers:{Cookie:"oma_access_token=trusted-staff; unrelated=private",Authorization:"Bearer forged","X-Internal-Token":"forged","X-Actor-ID":"forged",Origin:origin,"Content-Type":"application/json","Idempotency-Key":"action-key-0000001"},body});
}
describe("company Shipping BFF",()=>{
  beforeEach(()=>{vi.stubEnv("WEB_AUTH_MODE","oidc");vi.stubEnv("SHIPPING_COMPANY_BFF_ENABLED","true");vi.stubEnv("SHIPPING_COMPANY_UPSTREAM_URL","http://127.0.0.1:8012");});
  afterEach(()=>{vi.unstubAllGlobals();vi.unstubAllEnvs();});
  it("relays warehouse handover and strips the seal from the receipt", async () => {
    vi.stubEnv("SHIPPING_COMPANY_UPSTREAM_URL", undefined);
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://identity.test/api/v1");
    const receipt = {shipment_id:id,actor_id:id,assignment_version:2,revision:3,status:"HANDED_OVER",event_id:id,occurred_at:"2026-12-23T01:02:03Z"};
    const send = vi.fn().mockResolvedValue(Response.json({...receipt,seal_code:"private"}));
    vi.stubGlobal("fetch",send);
    const path=["shipments",id,"handover"];
    const body={assignment_version:2,expected_revision:2,seal_code:"QA-882"};
    expect((await handleCompanyShipping(request("POST",JSON.stringify({...body,actor_id:id})),path)).status).toBe(400);
    expect((await handleCompanyShipping(request("GET"),path)).status).toBe(405);
    const res=await handleCompanyShipping(request("POST",JSON.stringify(body)),path);
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual(receipt);
    expect(send).toHaveBeenCalledTimes(1);
    expect(send.mock.calls[0][0]).toBe("https://identity.test/api/v1/admin/shipping-api/shipments/"+id+"/handover");
  });
  it("uses the Identity relay with OIDC when no direct shipping provider is configured",async()=>{
    vi.stubEnv("SHIPPING_COMPANY_UPSTREAM_URL",undefined);
    vi.stubEnv("IDENTITY_UPSTREAM_URL","https://identity.test/api/v1");
    vi.stubEnv("WEB_PUBLIC_URL","https://store.test");
    const fetcher=vi.fn().mockImplementation(async()=>Response.json({items:[],total:0,offset:0,limit:50}));
    vi.stubGlobal("fetch",fetcher);
    expect((await handleCompanyShipping(request(),["shipments"])).status).toBe(200);
    expect(fetcher.mock.calls[0][0]).toBe("https://identity.test/api/v1/admin/shipping-api/workbench/shipments");
    expect(fetcher.mock.calls[0][1].headers.get("Cookie")).toBeNull();
    expect((await handleCompanyShipping(request("POST",'{"expected_version":1}'),["shipments",id,"accept"])).status).toBe(403);
    expect((await handleCompanyShipping(request("POST",'{"expected_version":1}',"https://store.test"),["shipments",id,"accept"])).status).not.toBe(403);
    expect(fetcher).toHaveBeenCalledTimes(2);
  });
  it("supports dispatcher assignment/history projections without forwarding private extra fields",async()=>{
    const assignment={shipment_id:id,driver_id:id,assigned_by:id,version:1,reason:"Dispatch",assigned_at:"2026-11-20T10:00:00Z"};
    const fetcher=vi.fn().mockImplementation(async()=>Response.json({...assignment,secret:"do-not-expose"}));vi.stubGlobal("fetch",fetcher);
    const current=await handleCompanyShipping(request(),["shipments",id,"assignment"]);expect(current.status).toBe(200);expect(await current.json()).toEqual(assignment);
    expect(fetcher.mock.calls[0][0]).toBe(`http://127.0.0.1:8012/api/v2/admin/shipping/shipments/${id}/assignment`);
    const save=await handleCompanyShipping(request("POST",JSON.stringify({driver_id:id,expected_version:0,reason:"Dispatch"})),["shipments",id,"assignment"]);expect(save.status).toBe(200);
    const init=fetcher.mock.calls[1][1];expect(init.headers.get("Idempotency-Key")).toBe("action-key-0000001");expect(init.headers.get("X-Actor-ID")).toBeNull();
    fetcher.mockResolvedValue(Response.json({items:[{...assignment,event_id:id,previous_driver_id:null,secret:"do-not-expose"}],total:1}));
    const history=await handleCompanyShipping(request(),["shipments",id,"assignment","history"]);expect(history.status).toBe(200);expect(await history.text()).not.toContain("do-not-expose");
    expect((await handleCompanyShipping(request("POST",'{"actor_id":"spoof"}'),["shipments",id,"assignment"])).status).toBe(400);
    expect((await handleCompanyShipping(request("POST","{}"),["shipments",id,"assignment","history"])).status).toBe(405);
  });
  it("routes dispatcher mutations through the Identity session relay",async()=>{
    vi.stubEnv("WEB_AUTH_MODE","identity-bff");vi.stubEnv("WEB_PUBLIC_URL","http://localhost:3000");vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP","true");vi.stubEnv("IDENTITY_UPSTREAM_URL","http://identity.test/api/v1");
    const assignment={shipment_id:id,driver_id:id,assigned_by:id,version:1,reason:"Dispatch",assigned_at:"2026-11-20T10:00:00Z"};
    const fetcher=vi.fn().mockResolvedValue(Response.json(assignment));vi.stubGlobal("fetch",fetcher);
    const req=new NextRequest("http://localhost:3000/api/admin/shipping/company/shipments",{method:"POST",headers:{Cookie:`OMAMA_SESSION=${id}`,Origin:"http://localhost:3000","Content-Type":"application/json","Idempotency-Key":"dispatch-session-key-01"},body:JSON.stringify({driver_id:id,expected_version:0,reason:"Dispatch"})});
    expect((await handleCompanyShipping(req,["shipments",id,"assignment"])).status).toBe(200);
    expect(fetcher.mock.calls[0][0]).toBe(`http://identity.test/api/v1/admin/shipping-api/shipments/${id}/assignment`);
    expect(fetcher.mock.calls[0][1].headers.get("Cookie")).toBe(`OMAMA_SESSION=${id}`);expect(fetcher.mock.calls[0][1].headers.get("Authorization")).toBeNull();
  });
  it("forwards only trusted bearer to exact owned read routes",async()=>{
    const fetcher=vi.fn().mockResolvedValue(Response.json({items:[],total:0,limit:50,offset:0}));vi.stubGlobal("fetch",fetcher);
    const response=await handleCompanyShipping(request(),["shipments"]);
    expect(response.status).toBe(200);expect(response.headers.get("cache-control")).toBe("private, no-store");
    const [url,init]=fetcher.mock.calls[0];expect(url).toBe("http://127.0.0.1:8012/api/v2/admin/shipping/workbench/shipments");
    expect(init.headers.get("Authorization")).toBe("Bearer trusted-staff");
    for(const key of ["Cookie","X-Actor-ID","X-Internal-Token"])expect(init.headers.get(key)).toBeNull();
    expect(init.redirect).toBe("manual");
  });
  it("preserves action payload/key without actor or token injection",async()=>{
    const fetcher=vi.fn().mockResolvedValue(Response.json({shipment_id:id,driver_id:id,assignment_version:1,accepted_at:"2026-11-20T10:00:00Z",access_token:"must-not-leak"}));vi.stubGlobal("fetch",fetcher);
    const response=await handleCompanyShipping(request("POST",'{"expected_version":1}'),["shipments",id,"accept"]);expect(response.status).toBe(200);expect(await response.text()).not.toContain("must-not-leak");
    const [url,init]=fetcher.mock.calls[0];expect(url).toBe(`http://127.0.0.1:8012/api/v2/admin/shipping/shipments/${id}/accept`);expect(init.headers.get("Idempotency-Key")).toBe("action-key-0000001");expect(init.body).toBe('{"expected_version":1}');
  });
  it("fails closed for disabled, missing credential and forged paths",async()=>{
    const fetcher=vi.fn();vi.stubGlobal("fetch",fetcher);
    vi.stubEnv("SHIPPING_COMPANY_BFF_ENABLED","false");expect((await handleCompanyShipping(request(),["shipments"])).status).toBe(404);
    vi.stubEnv("SHIPPING_COMPANY_BFF_ENABLED","true");vi.stubEnv("WEB_AUTH_MODE","identity-bff");expect((await handleCompanyShipping(request(),["shipments"])).status).toBe(401);
    vi.stubEnv("WEB_AUTH_MODE","oidc");expect((await handleCompanyShipping(new NextRequest("http://localhost:3000",{headers:{Authorization:"Bearer forged"}}),["shipments"])).status).toBe(401);
    expect((await handleCompanyShipping(request(),["shipments","../private"])).status).toBe(404);expect(fetcher).not.toHaveBeenCalled();
  });
  it("routes opaque sessions only through Identity without using a browser bearer",async()=>{
    vi.stubEnv("WEB_AUTH_MODE","identity-bff");vi.stubEnv("WEB_PUBLIC_URL","http://localhost:3000");vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP","true");vi.stubEnv("IDENTITY_UPSTREAM_URL","http://identity.test:8016/api/v1");
    const fetcher=vi.fn().mockResolvedValue(Response.json({items:[],total:0,limit:50,offset:0}));vi.stubGlobal("fetch",fetcher);
    const req=new NextRequest("http://localhost:3000/api/admin/shipping/company/shipments",{headers:{Cookie:`OMAMA_SESSION=${id}; oma_access_token=must-not-forward; unrelated=private`,Authorization:"Bearer forged"}});
    expect((await handleCompanyShipping(req,["shipments"])).status).toBe(200);
    const [url,init]=fetcher.mock.calls[0];expect(url).toBe("http://identity.test:8016/api/v1/admin/shipping-api/workbench/shipments");expect(init.headers.get("Cookie")).toBe(`OMAMA_SESSION=${id}`);expect(init.headers.get("Authorization")).toBeNull();expect(init.headers.get("Origin")).toBe("http://localhost:3000");
  });
  it("preserves mutation key and trusted Origin on the session relay without forwarding browser credentials",async()=>{
    vi.stubEnv("WEB_AUTH_MODE","identity-bff");vi.stubEnv("WEB_PUBLIC_URL","http://localhost:3000");vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP","true");vi.stubEnv("IDENTITY_UPSTREAM_URL","http://identity.test/api/v1");
    const fetcher=vi.fn().mockResolvedValue(Response.json({shipment_id:id,driver_id:id,assignment_version:1,accepted_at:"2026-11-20T10:00:00Z"}));vi.stubGlobal("fetch",fetcher);
    const req=new NextRequest("http://localhost:3000/api/admin/shipping/company/shipments",{method:"POST",headers:{Cookie:`OMAMA_SESSION=${id}; unrelated=private`,Authorization:"Bearer forged",Origin:"http://localhost:3000","Content-Type":"application/json","Idempotency-Key":"session-action-key-001"},body:'{"expected_version":1}'});
    expect((await handleCompanyShipping(req,["shipments",id,"accept"])).status).toBe(200);
    const [url,init]=fetcher.mock.calls[0];expect(url).toBe(`http://identity.test/api/v1/admin/shipping-api/shipments/${id}/accept`);expect(init.headers.get("Idempotency-Key")).toBe("session-action-key-001");expect(init.headers.get("Origin")).toBe("http://localhost:3000");expect(init.headers.get("Cookie")).toBe(`OMAMA_SESSION=${id}`);expect(init.headers.get("Authorization")).toBeNull();
  });
  it("rejects cross-origin, actor overrides, oversized and malformed bodies",async()=>{
    const fetcher=vi.fn();vi.stubGlobal("fetch",fetcher);
    expect((await handleCompanyShipping(request("POST",'{"expected_version":1}',"https://evil.test"),["shipments",id,"accept"])).status).toBe(403);
    expect((await handleCompanyShipping(request("POST",'{"expected_version":1,"actor_id":"spoof"}'),["shipments",id,"accept"])).status).toBe(400);
    expect((await handleCompanyShipping(request("POST","not-json"),["shipments",id,"accept"])).status).toBe(400);
    expect((await handleCompanyShipping(request("POST","x".repeat(4097)),["shipments",id,"accept"])).status).toBe(413);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("preserves conflict/auth status without relaying private diagnostics or redirects",async()=>{
    const fetcher=vi.fn().mockResolvedValue(Response.json({message:"secret diagnostic"},{status:409}));vi.stubGlobal("fetch",fetcher);
    const response=await handleCompanyShipping(request("POST",'{"expected_version":1}'),["shipments",id,"accept"]);expect(response.status).toBe(409);expect(await response.text()).not.toContain("secret diagnostic");
    fetcher.mockResolvedValue(new Response(null,{status:302,headers:{Location:"https://evil.test"}}));expect((await handleCompanyShipping(request(),["shipments"])).status).toBe(502);
  });
});
