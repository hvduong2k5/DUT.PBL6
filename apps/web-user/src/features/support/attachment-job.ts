import { readBoundedJSON, readCreateJSON, readCreateOwner } from "@/features/care-returns/create-session";
import { orderIdPattern, parseOptionsJson } from "@/features/care-returns/options-model";

class ScanError extends Error {}
const unsafeMessage = "Tệp bị chặn vì có dấu hiệu nguy hiểm. Hãy bỏ tệp này hoặc chọn tệp khác.";

const mimes = new Set(["image/jpeg", "image/png", "image/webp", "application/pdf"]);
function object(value: unknown): value is Record<string, unknown> { return !!value && typeof value === "object" && !Array.isArray(value); }
function data(raw: string): Record<string, unknown> {
  const value = parseOptionsJson(raw);
  if (!object(value) || Object.keys(value).length !== 1 || !object(value.data)) throw new Error("Invalid media response");
  return value.data;
}

/** One RAM-only job survives uncertain create/PUT/complete. Retry is manual only. */
export class TicketAttachmentJob {
  readonly localID: string;
  private readonly createKey: string;
  private readonly completeKey: string;
  private owner?: string;
  private body?: string;
  private session?: { id: string; url: string; headers: Record<string, string> };
  private stored = false;
  private ready = "";
  private busy = false;
  private blocked = false;
  get isBlocked() { return this.blocked; }
  constructor(readonly file: File, private fetcher: typeof fetch, uuid: () => string, private pageOrigin: string) {
    if (!mimes.has(file.type) || file.size<1 || file.size>10485760 || !file.name || file.name.includes("\0") || new TextEncoder().encode(file.name).length>255) throw new Error("Chỉ nhận ảnh/PDF không quá 10 MiB, tên tối đa 255 byte.");
    this.localID=uuid(); this.createKey=uuid(); this.completeKey=uuid();
  }
  async run(signal: AbortSignal): Promise<string> {
    if (this.blocked) throw new ScanError(unsafeMessage);
    if (this.busy) throw new Error("Tệp đang được xác minh.");
    // A method call would pass the job as the receiver of the browser's native fetch.
    const { fetcher } = this;
    this.busy=true;
    try {
      signal.throwIfAborted();
      const owner=await readCreateOwner(fetcher,signal);
      if (this.owner && this.owner!==owner) throw new Error("Owner changed");
      this.owner=owner;
      if (this.ready) return this.ready;
      if (!this.body) {
        const hash=await crypto.subtle.digest("SHA-256",await this.file.arrayBuffer());
        const checksum=Array.from(new Uint8Array(hash)).map(byte=>byte.toString(16).padStart(2,"0")).join("");
        this.body=JSON.stringify({purpose:"TICKET_ATTACHMENT",filename:this.file.name,mime_type:this.file.type,size_bytes:this.file.size,checksum_sha256:checksum});
      }
      if (!this.session) {
        const response=await fetcher("/api/support/media/upload-sessions",{method:"POST",credentials:"include",cache:"no-store",redirect:"error",headers:{"Content-Type":"application/json","Idempotency-Key":this.createKey},body:this.body,signal});
        const value=data(await readCreateJSON(response));
        if (typeof value.file_id!=="string" || !orderIdPattern.test(value.file_id) || value.purpose!=="TICKET_ATTACHMENT" || value.status!=="PENDING_UPLOAD" || value.method!=="PUT"
          || typeof value.upload_url!=="string" || !object(value.required_headers) || typeof value.upload_url_expires_at!=="string" || !Number.isFinite(Date.parse(value.upload_url_expires_at)) || Date.parse(value.upload_url_expires_at)<=Date.now()) throw new Error("Invalid session");
        const url=new URL(value.upload_url); const page=new URL(this.pageOrigin);
        const loopback=(host:string)=>["localhost","127.0.0.1","[::1]"].includes(host);
        if (url.username || url.password || url.hash || url.origin===page.origin || !(url.protocol==="https:" || url.protocol==="http:" && page.protocol==="http:" && loopback(url.hostname) && loopback(page.hostname))) throw new Error("Unsafe storage URL");
        const headers: Record<string,string>={};
        for (const [name,content] of Object.entries(value.required_headers)) {
          const key=name.toLowerCase();
          if (typeof content!=="string" || Object.hasOwn(headers,key) || !["content-type","x-amz-meta-sha256"].includes(key)
            || key==="content-type" && content!==this.file.type || key==="x-amz-meta-sha256" && content!==JSON.parse(this.body).checksum_sha256) throw new Error("Unsafe storage header");
          headers[key]=content;
        }
        if (headers["content-type"]!==this.file.type) throw new Error("Missing storage content type");
        this.session={id:value.file_id,url:url.href,headers};
      }
      if (!this.stored) {
        const response=await fetcher(this.session.url,{method:"PUT",headers:this.session.headers,body:this.file,credentials:"omit",redirect:"error",signal});
        if (!response.ok) {await response.body?.cancel(); throw new Error("Upload uncertain");}
        await response.body?.cancel(); this.stored=true;
      }
      const response=await fetcher(`/api/support/media/upload-sessions/${this.session.id}/complete`,{method:"POST",credentials:"include",cache:"no-store",redirect:"error",headers:{"Content-Type":"application/json","Idempotency-Key":this.completeKey},body:"{}",signal});
      if (response.status === 422 || response.status === 503) {
        const failure = parseOptionsJson(await readBoundedJSON(response, 8192));
        signal.throwIfAborted();
        if (object(failure) && response.status === 422 && failure.code === "MEDIA_UNSAFE") {
          this.blocked = true;
          throw new ScanError(unsafeMessage);
        }
        if (object(failure) && response.status === 503 && failure.code === "MEDIA_SCAN_UNAVAILABLE") {
          throw new ScanError("Dịch vụ quét tệp tạm thời gián đoạn. Hãy thử xác minh lại sau, không cần tải tệp lên lần nữa.");
        }
        throw new Error("Unverified file");
      }
      const value=data(await readCreateJSON(response));
      if (value.file_id!==this.session.id || value.purpose!=="TICKET_ATTACHMENT" || value.status!=="READY" || value.scan_status!=="CLEAN" || value.size_bytes!==this.file.size || value.mime_type!==this.file.type) throw new Error("Unverified file");
      if (await readCreateOwner(fetcher,signal)!==this.owner) throw new Error("Owner changed");
      signal.throwIfAborted(); this.ready=this.session.id; return this.ready;
    } catch (cause) {
      if (cause instanceof ScanError) throw cause;
      throw new Error("Tệp chưa xác minh READY/CLEAN. Hãy tiếp tục xác minh đúng tệp này hoặc bỏ tệp; chưa cần chọn và tải lại.");}
    finally {this.busy=false;}
  }
}
