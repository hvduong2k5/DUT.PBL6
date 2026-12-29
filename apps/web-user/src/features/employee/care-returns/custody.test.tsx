import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe,expect,it,vi } from "vitest";
import { custodyScope,parseCustody } from "./custody-model";
import { CustodySession } from "./custody-session";
import { CustodySnapshot } from "./custody";

const id="11111111-1111-4111-8111-111111111111",decision="22222222-2222-4222-8222-222222222222",owner="33333333-3333-4333-8333-333333333333",line="44444444-4444-4444-8444-444444444444";
const detail={case_id:id,order_id:owner,reverse_shipment_id:owner,status:"APPROVED",lines:[{case_line_id:line,requested_quantity:3}],decision:{decision_id:decision,decision_version:1,return_required:true,outcome:"APPROVED",lines:[{return_case_line_id:line,approved_quantity:2}]}};
const payload={data:{contract_version:"inventory-return-custody.v1",registration:{contract_version:"inventory-return-inspection-receipt.v1",request_id:owner,case_id:id,decision_id:decision,decision_version:1,order_id:owner,reverse_shipment_id:owner,scope_hash:"a".repeat(64),status:"REQUESTED",revision:1,created_at:"2026-01-01T00:00:00Z"},receipt:{receipt_id:owner,warehouse_id:owner,status:"RECEIVED_PENDING_INSPECTION",revision:1,received_at:"2026-01-02T00:00:00Z",lines:[{case_line_id:line,received_quantity:1}]}}};
function fixture(){
  let actor=owner,grants=["RETURN_CASE_VIEW"],clock=1000;
  let reply=async()=>Response.json(payload);
  const fetcher=vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{
    expect(init?.cache).toBe("no-store");expect(init?.credentials).toBe("include");expect(init?.redirect).toBe("error");expect(init?.method??"GET").toBe("GET");expect(init?.body).toBeUndefined();
    if(url==="/api/admin/session")return Response.json({authenticated:true,employee:{employeeId:actor},permissions:grants});
    if(String(url).endsWith("/custody"))return reply();
    return Response.json(detail);
  });
  const reader=new CustodySession(fetcher,owner,()=>clock);reader.mount();
  return {reader,fetcher,actor:(v:string)=>{actor=v;},grants:(v:string[])=>{grants=v;},clock:(v:number)=>{clock=v;},reply:(fn:()=>Promise<Response>)=>{reply=fn;}};
}
describe("read-only Care custody",()=>{
  it("binds retained approval and renders shortages without asserting QC, stock or refunds",()=>{
    const scope=custodyScope(detail,id),parsed=parseCustody(payload,id,scope);
    const html=renderToStaticMarkup(<CustodySnapshot value={parsed} scope={scope}/>);
    expect(html).toContain("chờ kiểm nhận");expect(html).toContain("Thiếu so với duyệt");expect(html).toContain("không tự từ chối hoàn tiền");expect(html).not.toContain("<button");
    const pending=parseCustody({data:{...payload.data,receipt:null}},id,scope);
    expect(renderToStaticMarkup(<CustodySnapshot value={pending} scope={scope}/>)).toContain("Không kết luận hàng chưa về kho");
    for(const receipt of [{...payload.data.receipt,received_by:"private"},{...payload.data.receipt,status:"INSPECTED"},{...payload.data.receipt,received_at:"2026-02-30T00:00:00Z"},{...payload.data.receipt,received_at:"2025-01-01T00:00:00Z"},...[-1,0,3,2147483648,null].map(q=>({...payload.data.receipt,lines:[{case_line_id:line,received_quantity:q}]})),{...payload.data.receipt,lines:[{case_line_id:owner,received_quantity:1}]}])expect(()=>parseCustody({data:{...payload.data,receipt}},id,scope)).toThrow();
    for(const registration of [{...payload.data.registration,case_id:owner},{...payload.data.registration,decision_id:owner},{...payload.data.registration,decision_version:2},{...payload.data.registration,reverse_shipment_id:line}])expect(()=>parseCustody({data:{...payload.data,registration}},id,scope)).toThrow();
    expect(()=>custodyScope({...detail,decision:{...detail.decision,lines:[{return_case_line_id:line,approved_quantity:4}]}},id)).toThrow();
  });
  it("checks current employee before and after disclosure and clears old data on reload",async()=>{
    const f=fixture();await f.reader.lookup(id);expect(f.reader.getSnapshot().phase).toBe("ready");expect(f.fetcher).toHaveBeenCalledTimes(4);
    f.reader.clear();expect(f.reader.getSnapshot().value).toBeUndefined();
    f.reply(async()=>{f.actor(line);return Response.json(payload);});await f.reader.lookup(id);expect(f.reader.getSnapshot().phase).toBe("error");expect(f.reader.getSnapshot().value).toBeUndefined();
    const denied=fixture();denied.grants([]);await denied.reader.lookup(id);expect(denied.fetcher).toHaveBeenCalledTimes(1);expect(denied.reader.getSnapshot().value).toBeUndefined();
  });
  it("ignores late responses after input change, hide or disposal and never persists or retries",async()=>{
    const f=fixture();let finish!:(r:Response)=>void;
    f.reply(()=>new Promise(resolve=>{finish=resolve;}));const pending=f.reader.lookup(id);
    await vi.waitFor(()=>expect(finish).toBeTypeOf("function"));f.reader.clear();finish(Response.json(payload));await pending;
    expect(f.reader.getSnapshot().phase).toBe("idle");expect(f.reader.getSnapshot().value).toBeUndefined();
    const closed=fixture();closed.reader.dispose();await closed.reader.lookup(id);expect(closed.fetcher).not.toHaveBeenCalled();
  });
  it("handles disabled, auth, mismatch and throttling without stale fallback or automatic requests",async()=>{
    const f=fixture();await f.reader.lookup("invalid");expect(f.fetcher).not.toHaveBeenCalled();
    for(const status of [401,403,404,409,503]){f.reply(async()=>Response.json({message:"private"},{status}));await f.reader.lookup(id);expect(f.reader.getSnapshot().value).toBeUndefined();expect(f.reader.getSnapshot().message).not.toContain("private");}
    f.reply(async()=>Response.json({},{status:429,headers:{"Retry-After":"5"}}));await f.reader.lookup(id);const count=f.fetcher.mock.calls.length;await f.reader.lookup(id);expect(f.fetcher).toHaveBeenCalledTimes(count);
    f.clock(7000);f.reply(async()=>Response.json(payload));await f.reader.lookup(id);expect(f.reader.getSnapshot().phase).toBe("ready");
  });
});
