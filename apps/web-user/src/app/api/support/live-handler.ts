import { NextRequest, NextResponse } from "next/server";
import { withCustomerAuth } from "@/lib/auth/customer-auth";
import { credentialHeaders } from "@/lib/auth/server-credential";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { careTicketsEnabled } from "@/lib/support/care-rollout";

const id = "[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
const getPath = new RegExp(`^(?:tickets(?:/${id})?|media/${id}/access)$`, "u");
const postPath = new RegExp(`^(?:tickets(?:/${id}/messages)?|media/upload-sessions(?:/${id}/complete)?)$`, "u");
function failure(status: number, code: string) { return NextResponse.json({ code, message: "Không thể xử lý Ticket. Kiểm tra đăng nhập, quyền sở hữu hoặc thử lại.", requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } }); }
export async function handleLiveSupport(request: NextRequest, path: string[]) {
  if (!careTicketsEnabled()) return failure(404, "NOT_FOUND");
  const joined = path.join("/");
  if (request.method === "POST" && !hasTrustedOrigin(request)) return failure(403, "UNTRUSTED_ORIGIN");
  if (!(request.method === "GET" && getPath.test(joined) || request.method === "POST" && postPath.test(joined))) return failure(404, "NOT_FOUND");
  return withCustomerAuth(request, async credential => {
    try {
      if (!credential) return failure(401, "AUTH_REQUIRED");
      if (request.method === "POST" && !hasTrustedOrigin(request)) return failure(403, "UNTRUSTED_ORIGIN");
      const headers = credentialHeaders(new Headers({ Accept: "application/json" }), credential);
      let body: string | undefined;
      if (request.method === "POST") {
        if ((request.headers.get("content-type") ?? "").split(";", 1)[0].trim().toLowerCase() !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
        const key = request.headers.get("idempotency-key") ?? "";
        if (!/^[!-~]{16,128}$/u.test(key)) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
        const reader = request.body?.getReader(); if (!reader) return failure(400, "INVALID_ARGUMENT");
        let length = 0; const chunks: Uint8Array[] = [];
        while (true) { const part = await reader.read(); if (part.done) break; length += part.value.length; if (length > 65536) { await reader.cancel(); return failure(413, "REQUEST_TOO_LARGE"); } chunks.push(part.value); }
        const bytes = new Uint8Array(length); let offset = 0; for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
        body = new TextDecoder().decode(bytes);
        let input; try { input = JSON.parse(body); if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error(); } catch { return failure(400, "INVALID_JSON"); }
        if (joined === "media/upload-sessions" && input.purpose !== "TICKET_ATTACHMENT") return failure(400, "INVALID_MEDIA_PURPOSE");
        headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
      }
      const query = request.nextUrl.searchParams;
      if ([...query.keys()].some(key => !["limit", "cursor"].includes(key)) || joined !== "tickets" && query.size) return failure(400, "INVALID_QUERY");
      const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
      const complete = request.method === "POST" && new RegExp(`^media/upload-sessions/${id}/complete$`, "u").test(joined);
      const response = await fetch(`${base}/care-api/${joined}${query.size ? "?" + query : ""}`, { method: request.method, headers, body, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(complete ? 180000 : 12000) });
      if (response.status >= 300 && response.status < 400) return failure(502, "INVALID_UPSTREAM_RESPONSE");
      const payload = await response.json();
      const result = NextResponse.json(payload, { status: response.status, headers: { "Cache-Control": "no-store" } });
      const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After", retry);
      return result;
    } catch { return failure(503, "CARE_UPSTREAM_UNAVAILABLE"); }
  });
}
