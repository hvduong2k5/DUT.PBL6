import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe,expect,it,vi } from "vitest";
import { parseExamination } from "./examination-model";
import { ExaminationSession } from "./examination-session";
import { ExaminationSnapshot } from "./examination";
import { examinationCase as id,examinationOwner as owner,examinationLine as line,examinationFixture } from "./examination-fixture";

function fixture(){
  let actor=owner,grants=["RETURN_CASE_VIEW"],clock=1000;
  let reply=async()=>Response.json(examinationFixture());
  const fetcher=vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{
    expect(init?.cache).toBe("no-store");expect(init?.credentials).toBe("include");expect(init?.redirect).toBe("error");expect(init?.method??"GET").toBe("GET");expect(init?.body).toBeUndefined();
    if(url==="/api/admin/session")return Response.json({authenticated:true,employee:{employeeId:actor},permissions:grants});
    expect(url).toBe(`/api/admin/care-returns/cases/${id}/examination`);return reply();
  });
  const reader=new ExaminationSession(fetcher,owner,()=>clock);reader.mount();
  return {reader,fetcher,actor:(v:string)=>{actor=v;},grants:(v:string[])=>{grants=v;},clock:(v:number)=>{clock=v;},reply:(fn:()=>Promise<Response>)=>{reply=fn;}};
}
describe("retained examination read",()=>{
  it("leaves loading on timeout without retaining a result",async()=>{
    const controller=new AbortController();
    const timeout=vi.spyOn(AbortSignal,"timeout").mockReturnValue(controller.signal);
    try {
      const f=fixture();
      f.reply(async()=>{controller.abort(new DOMException("Timed out","TimeoutError"));return Response.json(examinationFixture());});
      await f.reader.lookup(id);
      expect(f.reader.getSnapshot().phase).toBe("error");
      expect(f.reader.getSnapshot().value).toBeUndefined();
    } finally {timeout.mockRestore();}
  });
  it("validates complete scope/counts and renders facts without business actions",()=>{
    const value=parseExamination(examinationFixture(),id);
    const html=renderToStaticMarkup(<ExaminationSnapshot value={value}/>);
    expect(html).toContain("chờ quyết định xử lý");expect(html).toContain("không phải số lượng được hoàn tiền");expect(html).toContain("không cho phép nhập tồn bán được");expect(html).not.toContain("<button");
    expect(renderToStaticMarkup(<ExaminationSnapshot value={parseExamination(examinationFixture(false),id)}/>)).toContain("không kết luận kho chưa kiểm nhận");
    const original=examinationFixture();const observation=original.data.observation!;
    for(const bad of [
      {...original,data:{...original.data,private:"secret"}},
      {...original,data:{...original.data,approved_scope:{...original.data.approved_scope,case_id:owner}}},
      {...original,data:{...original.data,approved_scope:{...original.data.approved_scope,lines:[original.data.approved_scope.lines[0],original.data.approved_scope.lines[0]]}}},
      ...[-1,3,2147483648,null,1.5,"1"].map(q=>({data:{...original.data,observation:{...observation,lines:[{...observation.lines[0],intact_quantity:q}]}}})),
      ...[{...observation,inspected_by:"private"},{...observation,disposition:"SELLABLE"},{...observation,recorded_at:"2026-02-30T00:00:00Z"},{...observation,lines:[]},{...observation,lines:[{...observation.lines[0],case_line_id:owner}]},{...observation,lines:[{...observation.lines[0],intact_quantity:0}]}].map(o=>({data:{...original.data,observation:o}}))
    ])expect(()=>parseExamination(bad,id)).toThrow();
  });
  it("checks employee before/after read and never displays switched or revoked data",async()=>{
    const f=fixture();await f.reader.lookup(id);expect(f.reader.getSnapshot().phase).toBe("ready");expect(f.fetcher).toHaveBeenCalledTimes(3);
    f.reply(async()=>{f.actor(line);return Response.json(examinationFixture());});await f.reader.lookup(id);expect(f.reader.getSnapshot().value).toBeUndefined();expect(f.reader.getSnapshot().phase).toBe("error");
    const revoked=fixture();revoked.reply(async()=>{revoked.grants([]);return Response.json(examinationFixture());});await revoked.reader.lookup(id);expect(revoked.reader.getSnapshot().value).toBeUndefined();
    const denied=fixture();denied.grants([]);await denied.reader.lookup(id);expect(denied.fetcher).toHaveBeenCalledTimes(1);
  });
  it("clears data and rejects late responses after input/hide/disposal",async()=>{
    const f=fixture();let finish!:(r:Response)=>void;
    f.reply(()=>new Promise(resolve=>{finish=resolve;}));const pending=f.reader.lookup(id);
    await vi.waitFor(()=>expect(finish).toBeTypeOf("function"));f.reader.clear();finish(Response.json(examinationFixture()));await pending;
    expect(f.reader.getSnapshot().phase).toBe("idle");expect(f.reader.getSnapshot().value).toBeUndefined();
    f.reader.dispose();await f.reader.lookup(id);expect(f.fetcher).toHaveBeenCalledTimes(2);
  });
  it("keeps errors empty and handles Retry-After without automatic retry",async()=>{
    for(const status of [401,403,404,409,429,502,503]){
      const f=fixture();await f.reader.lookup(id);f.reply(async()=>Response.json({private:"secret"},{status,headers:{"Retry-After":"3"}}));
      await f.reader.lookup(id);expect(f.reader.getSnapshot().value).toBeUndefined();expect(f.reader.getSnapshot().message).not.toContain("secret");
      const calls=f.fetcher.mock.calls.length;await f.reader.lookup(id);expect(f.fetcher).toHaveBeenCalledTimes(calls);
      f.clock(5000);await f.reader.lookup(id);expect(f.fetcher.mock.calls.length).toBeGreaterThan(calls);
    }
  });
});
