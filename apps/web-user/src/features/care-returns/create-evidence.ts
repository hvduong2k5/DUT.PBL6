import { orderIdPattern, parseOptionsJson } from "./options-model";
import { readCreateJSON, readCreateOwner } from "./create-session";

const mimes = new Set(["image/jpeg", "image/png", "image/webp"]);
export function validateEvidenceFile(file: File) {
  if (!mimes.has(file.type) || file.size < 1 || file.size > 10485760 || !file.name || file.name.includes("\0") || new TextEncoder().encode(file.name).length > 255) throw new Error("Chọn ảnh JPEG/PNG/WebP, tối đa 10 MiB và tên tối đa 255 byte.");
}
function object(value: unknown): value is Record<string, unknown> { return !!value && typeof value === "object" && !Array.isArray(value); }
function data(raw: string): Record<string, unknown> {
  const root = parseOptionsJson(raw);
  if (!object(root) || Object.keys(root).length !== 1 || !object(root.data)) throw new Error("Invalid evidence response");
  return root.data;
}
/** Mutable job stays in RAM only. Each explicit retry reuses its original phase keys. */
export class ReturnEvidenceJob {
  private body?: string;
  private session?: { id: string; url: string; headers: Record<string, string> };
  private stored = false;
  private readyID = "";
  private busy = false;
  private readonly createKey: string;
  private readonly completeKey: string;
  constructor(readonly file: File, private owner: string, private fetcher: typeof fetch, uuid: () => string, private pageOrigin: string) {
    validateEvidenceFile(file); this.createKey = uuid(); this.completeKey = uuid();
  }
  async run(signal: AbortSignal): Promise<string> {
    if (this.busy) throw new Error("Ảnh đang được xử lý.");
    this.busy = true;
    try {
      signal.throwIfAborted();
      if (await readCreateOwner(this.fetcher, signal) !== this.owner) throw new Error("Owner changed");
      if (this.readyID) return this.readyID;
      if (!this.body) {
        const hash = await crypto.subtle.digest("SHA-256", await this.file.arrayBuffer());
        const checksum = Array.from(new Uint8Array(hash)).map(byte => byte.toString(16).padStart(2, "0")).join("");
        this.body = JSON.stringify({ purpose: "RETURN_EVIDENCE", filename: this.file.name, mime_type: this.file.type, size_bytes: this.file.size, checksum_sha256: checksum });
      }
      if (!this.session) {
        const response = await this.fetcher("/api/care-returns/media/upload-sessions", { method: "POST", credentials: "include", cache: "no-store", redirect: "error", headers: { "Content-Type": "application/json", "Idempotency-Key": this.createKey }, body: this.body, signal });
        const value = data(await readCreateJSON(response));
        const keys = ["file_id", "purpose", "status", "upload_url", "method", "required_headers", "upload_url_expires_at"];
        if (Object.keys(value).length !== keys.length || !keys.every(key => Object.hasOwn(value, key)) || typeof value.file_id !== "string" || !orderIdPattern.test(value.file_id)
          || value.purpose !== "RETURN_EVIDENCE" || value.status !== "PENDING_UPLOAD" || value.method !== "PUT" || typeof value.upload_url !== "string"
          || typeof value.upload_url_expires_at !== "string" || !Number.isFinite(Date.parse(value.upload_url_expires_at)) || Date.parse(value.upload_url_expires_at) <= Date.now() || !object(value.required_headers)) throw new Error("Invalid session");
        const target = new URL(value.upload_url); const page = new URL(this.pageOrigin);
        const loopback = (host: string) => ["localhost", "127.0.0.1", "[::1]"].includes(host);
        if (target.username || target.password || target.hash || target.origin === page.origin || !(target.protocol === "https:" || page.protocol === "http:" && loopback(page.hostname) && target.protocol === "http:" && loopback(target.hostname))) throw new Error("Unsafe upload URL");
        const headers: Record<string, string> = {};
        for (const [name, content] of Object.entries(value.required_headers)) {
          const key = name.toLowerCase();
          if (typeof content !== "string" || Object.hasOwn(headers, key) || !["content-type", "x-amz-meta-sha256"].includes(key)
            || key === "content-type" && content !== this.file.type || key === "x-amz-meta-sha256" && content !== JSON.parse(this.body).checksum_sha256) throw new Error("Unsafe upload header");
          headers[key] = content;
        }
        if (headers["content-type"] !== this.file.type) throw new Error("Missing upload content type");
        this.session = { id: value.file_id, url: target.href, headers };
      }
      if (!this.stored) {
        const response = await this.fetcher(this.session.url, { method: "PUT", headers: this.session.headers, body: this.file, credentials: "omit", redirect: "error", signal });
        if (!response.ok) { await response.body?.cancel(); throw new Error("Storage write uncertain"); }
        await response.body?.cancel(); this.stored = true;
      }
      const response = await this.fetcher(`/api/care-returns/media/upload-sessions/${this.session.id}/complete`, { method: "POST", credentials: "include", cache: "no-store", redirect: "error", headers: { "Content-Type": "application/json", "Idempotency-Key": this.completeKey }, body: "{}", signal });
      const value = data(await readCreateJSON(response));
      if (value.file_id !== this.session.id || value.purpose !== "RETURN_EVIDENCE" || value.status !== "READY" || value.scan_status !== "CLEAN" || value.size_bytes !== this.file.size || value.mime_type !== this.file.type) throw new Error("Evidence not verified");
      if (await readCreateOwner(this.fetcher, signal) !== this.owner) throw new Error("Owner changed");
      signal.throwIfAborted(); this.readyID = this.session.id; return this.readyID;
    } catch { throw new Error("Ảnh chưa được xác minh READY/CLEAN. Có thể thử lại đúng tác vụ ảnh này hoặc bỏ ảnh; ảnh chưa gắn vào hồ sơ."); }
    finally { this.busy = false; }
  }
}
