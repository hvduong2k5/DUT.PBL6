import { describe, expect, it, vi } from "vitest";
import { TicketAttachmentJob } from "./attachment-job";
const owner="22222222-2222-4222-8222-222222222222",id="33333333-3333-4333-8333-333333333333";
function fixture(fault=""){
  const file=new File(["synthetic PDF"],"record.pdf",{type:"application/pdf"});let failures=0;let who=owner;
  const calls:Array<{url:string;init?:RequestInit}>=[];
  const fetcher=vi.fn(async(url:RequestInfo|URL,init?:RequestInit)=>{
    calls.push({url:String(url),init});
    if(url==="/api/auth/me") return Response.json({authenticated:true,customerAccess:true,principal:{principalType:"CUSTOMER",principalId:who}});
    if(String(url).endsWith("/media/upload-sessions")){
      if(fault==="session"&&failures++===0)throw new Error("lost create response");
      return Response.json({data:{file_id:id,purpose:"TICKET_ATTACHMENT",status:"PENDING_UPLOAD",method:"PUT",upload_url:"https://objects.test/signed",required_headers:{"Content-Type":file.type,"X-Amz-Meta-Sha256":JSON.parse(String(init?.body)).checksum_sha256},upload_url_expires_at:new Date(Date.now()+60000).toISOString()}});
    }
    if(init?.method==="PUT"){if(fault==="put"&&failures++===0)throw new Error("uncertain PUT");return new Response(null,{status:200});}
    if(String(url).endsWith("/complete")){
      if (fault === "unsafe") return Response.json({ code: "MEDIA_UNSAFE", message: "private" }, { status: 422 });
      if (fault === "offline" && failures++ === 0) return Response.json({ code: "MEDIA_SCAN_UNAVAILABLE" }, { status: 503 });
      if (fault === "ambiguous") return Response.json({ code: "MEDIA_UNSAFE" }, { status: 503 });
      if(fault==="complete"&&failures++===0)throw new Error("Identity timeout / lost winner response");
      return Response.json({data:{file_id:fault==="wrong-id"?owner:id,purpose:fault==="wrong-purpose"?"RETURN_EVIDENCE":"TICKET_ATTACHMENT",status:"READY",scan_status:fault==="scan"?"PENDING":"CLEAN",mime_type:file.type,size_bytes:file.size}});
    }throw new Error("Unexpected route");
  });
  return {job:new TicketAttachmentJob(file,fetcher,()=>crypto.randomUUID(),"https://web.test"),calls,fetcher,who:(v:string)=>{who=v;}};
}
describe("Ticket attachment retains upload through uncertain verification",()=>{
  it("blocks confirmed unsafe files even when retry is invoked directly", async () => {
    const { job, calls } = fixture("unsafe");
    const signal = new AbortController().signal;
    await expect(job.run(signal)).rejects.toThrow("dấu hiệu nguy hiểm");
    expect(job.isBlocked).toBe(true);
    await expect(job.run(signal)).rejects.toThrow("dấu hiệu nguy hiểm");
    expect(calls.filter(c => c.url.endsWith("/complete"))).toHaveLength(1);
  });
  it("retries a scanner outage with the same completion key and no second PUT", async () => {
    const { job, calls } = fixture("offline");
    const signal = new AbortController().signal;
    await expect(job.run(signal)).rejects.toThrow("tạm thời gián đoạn");
    expect(job.isBlocked).toBe(false);
    await expect(job.run(signal)).resolves.toBe(id);
    expect(calls.filter(c => c.init?.method === "PUT")).toHaveLength(1);
    const attempts = calls.filter(c => c.url.endsWith("/complete"));
    expect(attempts).toHaveLength(2);
    expect(attempts[1]).toEqual(attempts[0]);
  });
  it("does not label an ambiguous response as unsafe", async () => {
    const { job } = fixture("ambiguous");
    await expect(job.run(new AbortController().signal)).rejects.toThrow("READY/CLEAN");
    expect(job.isBlocked).toBe(false);
  });
  it("retries the same file_id and complete key without creating or uploading again",async()=>{
    const f=fixture("complete");await expect(f.job.run(new AbortController().signal)).rejects.toThrow("READY/CLEAN");
    expect(await f.job.run(new AbortController().signal)).toBe(id);
    expect(f.calls.filter(c=>c.url.endsWith("/media/upload-sessions"))).toHaveLength(1);expect(f.calls.filter(c=>c.init?.method==="PUT")).toHaveLength(1);
    const complete=f.calls.filter(c=>c.url.endsWith("/complete"));expect(complete).toHaveLength(2);expect(complete[0].url).toBe(complete[1].url);expect(complete[0].init?.headers).toEqual(complete[1].init?.headers);expect(complete[0].init?.body).toBe(complete[1].init?.body);
    expect(await f.job.run(new AbortController().signal)).toBe(id);expect(f.calls.filter(c=>c.url.endsWith("/complete"))).toHaveLength(2);
  });
  it("retains original phase keys for uncertain create and PUT",async()=>{
    for(const fault of ["session","put"]){const f=fixture(fault);await expect(f.job.run(new AbortController().signal)).rejects.toThrow();expect(await f.job.run(new AbortController().signal)).toBe(id);
      const sessions=f.calls.filter(c=>c.url.endsWith("/media/upload-sessions"));if(fault==="session"){expect(sessions).toHaveLength(2);expect(sessions[0].init?.headers).toEqual(sessions[1].init?.headers);expect(sessions[0].init?.body).toBe(sessions[1].init?.body);}
    }
  });
  it("never releases wrong/unverified media and rejects changed owner or abort",async()=>{
    for(const fault of ["scan","wrong-id","wrong-purpose"]){const f=fixture(fault);await expect(f.job.run(new AbortController().signal)).rejects.toThrow("READY/CLEAN");}
    const f=fixture("complete");await expect(f.job.run(new AbortController().signal)).rejects.toThrow();f.who(id);await expect(f.job.run(new AbortController().signal)).rejects.toThrow();expect(f.calls.filter(c=>c.url.endsWith("/complete"))).toHaveLength(1);
    const g=fixture();const controller=new AbortController();controller.abort();await expect(g.job.run(controller.signal)).rejects.toThrow();expect(g.calls).toHaveLength(0);
  });
  it("calls browser fetch without using the attachment job as its receiver", async () => {
    const { job, fetcher } = fixture();
    await expect(job.run(new AbortController().signal)).resolves.toBe(id);
    expect(fetcher.mock.contexts).toEqual([undefined, undefined, undefined, undefined, undefined]);
  });
  it("does not send customer cookies or authorization to storage",async()=>{
    const f=fixture();expect(await f.job.run(new AbortController().signal)).toBe(id);const put=f.calls.find(c=>c.init?.method==="PUT")!;expect(put.init?.credentials).toBe("omit");expect(put.init?.redirect).toBe("error");expect(Object.keys(put.init?.headers??{})).toEqual(["content-type","x-amz-meta-sha256"]);
  });
});
