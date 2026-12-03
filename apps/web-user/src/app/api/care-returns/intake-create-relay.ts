import { NextRequest, NextResponse } from "next/server";
import { withCustomerAuth } from "@/lib/auth/customer-auth";
import { credentialHeaders } from "@/lib/auth/server-credential";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { parseCustomerIntakeCommand, parseCustomerIntakeReceipt } from "@/features/care-returns/intake-create-model";

function failure(status: number, code: string) {
  return NextResponse.json({ code, message: "Chưa thể xác nhận yêu cầu trả hàng. Giữ nguyên nội dung và khóa ban đầu; không tự tạo yêu cầu mới.", requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
async function boundedText(stream: ReadableStream<Uint8Array> | null): Promise<string> {
  if (!stream) throw new Error("Missing body");
  const reader = stream.getReader(); const chunks: Uint8Array[] = []; let size = 0;
  try {
    while (true) {
      const part = await reader.read(); if (part.done) break;
      size += part.value.length;
      if (size > 65536) { await reader.cancel(); throw new RangeError("Body limit"); }
      chunks.push(part.value);
    }
  } finally { reader.releaseLock(); }
  const bytes = new Uint8Array(size); let offset = 0;
  for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes);
}
/** One fetch only. No body rewriting, automatic replay, key replacement or legacy fallback. */
export async function handleCustomerIntakeCreate(request: NextRequest) {
  if (process.env.CARE_RETURNS_ENABLED !== "true" || process.env.CARE_RETURN_CREATE_ENABLED !== "true"
    || process.env.CARE_RETURN_INTAKE_HISTORY_ENABLED !== "true" || request.method !== "POST"
    || request.nextUrl.pathname !== "/api/care-returns/returns/intakes") return failure(404, "NOT_FOUND");
  try { if (!hasTrustedOrigin(request)) return failure(403, "UNTRUSTED_ORIGIN"); }
  catch { return failure(500, "AUTH_CONFIGURATION_ERROR"); }
  if (request.url.includes("?")) return failure(400, "INVALID_QUERY");
  const result = await withCustomerAuth(request, async credential => {
    if (!credential) return failure(401, "AUTH_REQUIRED");
    const key = request.headers.get("idempotency-key") ?? "";
    if (!/^[!-~]{16,128}$/u.test(key)) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
    if (!/^application\/json(?:\s*;\s*charset\s*=\s*(?:utf-8|"utf-8"))?\s*$/iu.test(request.headers.get("content-type") ?? "")) return failure(415, "UNSUPPORTED_MEDIA_TYPE");
    let body: string; let order: string;
    try { body = await boundedText(request.body); order = parseCustomerIntakeCommand(body).order_id; }
    catch (cause) { return failure(cause instanceof RangeError ? 413 : 400, "INVALID_ARGUMENT"); }
    try {
      const headers = credentialHeaders(new Headers({ Accept: "application/json", "Content-Type": "application/json", "Idempotency-Key": key }), credential);
      const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
      const response = await fetch(`${base}/care-returns-api/returns/intakes`, { method: "POST", headers, body, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(12000) });
      if (response.status === 200 || response.status === 201) {
        if (!/^application\/json(?:\s*;|$)/iu.test(response.headers.get("content-type") ?? "")) return failure(502, "INVALID_UPSTREAM_RESPONSE");
        try {
          const data = parseCustomerIntakeReceipt(await boundedText(response.body), order);
          return NextResponse.json({ data }, { status: response.status, headers: { "Cache-Control": "no-store" } });
        } catch { return failure(502, "INVALID_UPSTREAM_RESPONSE"); }
      }
      // Never relay untrusted error bodies/headers. Every failure may be uncertain.
      await response.body?.cancel();
      const codes: Record<number, string> = { 400: "INVALID_ARGUMENT", 401: "UNAUTHENTICATED", 403: "FORBIDDEN", 404: "NOT_FOUND", 409: "CONFLICT", 413: "REQUEST_TOO_LARGE", 415: "UNSUPPORTED_MEDIA_TYPE", 429: "RATE_LIMITED", 500: "CARE_UPSTREAM_UNAVAILABLE", 502: "CARE_UPSTREAM_UNAVAILABLE", 503: "CARE_UPSTREAM_UNAVAILABLE" };
      const safe = failure(codes[response.status] ? response.status : 502, codes[response.status] ?? "INVALID_UPSTREAM_RESPONSE");
      const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) safe.headers.set("Retry-After", retry);
      return safe;
    } catch { return failure(503, "CARE_UPSTREAM_UNAVAILABLE"); }
  });
  result.headers.set("Cache-Control", "no-store");
  if (!result.ok && !(await result.clone().json()).requestId) {
    const payload = await result.clone().json();
    const safe = failure(result.status, new Set(["AUTH_REQUIRED", "SESSION_EXPIRED", "SESSION_INVALID", "AUTH_PROVIDER_UNAVAILABLE", "AUTH_CONFIGURATION_ERROR"]).has(payload.code) ? payload.code : "AUTH_PROVIDER_UNAVAILABLE");
    for (const cookie of result.headers.getSetCookie()) safe.headers.append("Set-Cookie", cookie);
    return safe;
  }
  return result;
}
