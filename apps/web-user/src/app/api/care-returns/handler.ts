import { NextRequest, NextResponse } from "next/server";
import { withCustomerAuth } from "@/lib/auth/customer-auth";
import { credentialHeaders } from "@/lib/auth/server-credential";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { parseOptionsJson, parseReturnOptions } from "@/features/care-returns/options-model";
import { parseCustomerIntakeHistory } from "@/features/care-returns/intake-history-model";
import { handleCustomerIntakeCreate } from "./intake-create-relay";

const id = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
const getPath = new RegExp(`^(?:returns(?:/${id})?|media/${id}/access)$`, "u");
const optionsPath = new RegExp(`^returns/orders/${id}/intake-options$`, "u");
const historyPath = new RegExp(`^returns/orders/${id}/intakes$`, "u");
const postPath = new RegExp(`^(?:returns/${id}/(?:supplements|replacement-confirmation)|media/upload-sessions(?:/${id}/complete)?)$`, "u");
const statuses = new Set(["REQUESTED", "NEEDS_INFORMATION", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "REJECTED", "IN_FULFILLMENT", "COMPLETED", "CLOSED"]);
function failure(status: number, code: string) {
  return NextResponse.json({ code, message: "Không thể xử lý hồ sơ trả hàng. Kiểm tra đăng nhập hoặc thử lại.", requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
async function boundedJson(body: ReadableStream<Uint8Array> | null, limit: number, parse: (text: string) => unknown = JSON.parse): Promise<Record<string, unknown>> {
  if (!body) throw new Error("missing body");
  const reader = body.getReader(); const chunks: Uint8Array[] = []; let size = 0;
  while (true) {
    const chunk = await reader.read(); if (chunk.done) break;
    size += chunk.value.length;
    if (size > limit) { await reader.cancel(); throw new RangeError("body limit"); }
    chunks.push(chunk.value);
  }
  const bytes = new Uint8Array(size); let offset = 0;
  for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  const input: unknown = parse(new TextDecoder().decode(bytes));
  if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("object required");
  return input as Record<string, unknown>;
}
export async function handleCareReturns(request: NextRequest, path: string[]) {
  if (process.env.CARE_RETURNS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  const joined = path.join("/");
  if (path.length === 2 && joined === "returns/intakes") return handleCustomerIntakeCreate(request);
  const options = optionsPath.test(joined);
  const history = historyPath.test(joined);
  const privateRead = options || history;
  if (options && process.env.CARE_RETURN_OPTIONS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (history && process.env.CARE_RETURN_INTAKE_HISTORY_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (!(request.method === "GET" && (getPath.test(joined) || privateRead) || request.method === "POST" && postPath.test(joined))) return failure(404, "NOT_FOUND");
  if (privateRead && (request.body !== null || request.headers.has("transfer-encoding") || request.headers.has("content-length") && request.headers.get("content-length") !== "0")) return failure(400, "INVALID_ARGUMENT");
  if (request.method === "POST" && !hasTrustedOrigin(request)) return failure(403, "UNTRUSTED_ORIGIN");
  const query = request.nextUrl.searchParams;
  const names = new Set<string>();
  if (history && request.nextUrl.search.length > 129) return failure(400, "INVALID_QUERY");
  for (const [name, value] of query) {
    if (history) {
      if (name !== "after_intake_id" || names.has(name) || !new RegExp(`^${id}$`, "u").test(value)) return failure(400, "INVALID_QUERY");
      names.add(name); continue;
    }
    if (joined !== "returns" || names.has(name)) return failure(400, "INVALID_QUERY");
    names.add(name);
    if ((name === "page" || name === "pageSize") && /^[1-9][0-9]{0,3}$/u.test(value) && (name === "page" || Number(value) <= 100)) continue;
    if (name === "status" && statuses.has(value)) continue;
    return failure(400, "INVALID_QUERY");
  }
  const result = await withCustomerAuth(request, async credential => {
    if (!credential) return failure(401, "AUTH_REQUIRED");
    try {
      const headers = credentialHeaders(new Headers({ Accept: "application/json" }), credential);
      let body: string | undefined;
      if (request.method === "POST") {
        if ((request.headers.get("content-type") ?? "").split(";", 1)[0].trim().toLowerCase() !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
        const key = request.headers.get("idempotency-key") ?? "";
        if (!/^[!-~]{16,128}$/u.test(key)) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
        let input: Record<string, unknown>;
        try { input = await boundedJson(request.body, 65536); } catch (error) { return failure(error instanceof RangeError ? 413 : 400, "INVALID_ARGUMENT"); }
        if (joined === "media/upload-sessions" && input.purpose !== "RETURN_EVIDENCE") return failure(400, "INVALID_MEDIA_PURPOSE");
        if (joined.endsWith("/complete") && Object.keys(input).length) return failure(400, "INVALID_ARGUMENT");
        if (joined.endsWith("/replacement-confirmation") && (Object.keys(input).length !== 1 || input.action !== "CONFIRM")) return failure(400, "INVALID_ARGUMENT");
        if (joined.endsWith("/supplements") && Object.keys(input).some(name => !["message", "fileIds", "expected_revision"].includes(name))) return failure(400, "INVALID_ARGUMENT");
        headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
        body = JSON.stringify(input);
      }
      const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
      const complete = request.method === "POST" && new RegExp(`^media/upload-sessions/${id}/complete$`, "u").test(joined);
      const response = await fetch(`${base}/care-returns-api/${joined}${query.size ? "?" + query : ""}`, { method: request.method, headers, body, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(complete ? 180000 : 12000) });
      if (response.status >= 300 && response.status < 400 || !(response.headers.get("content-type") ?? "").toLowerCase().startsWith("application/json")) return failure(502, "INVALID_UPSTREAM_RESPONSE");
      let payload: Record<string, unknown>;
      try { payload = await boundedJson(response.body, history ? 65536 : 1 << 20, privateRead ? parseOptionsJson : JSON.parse); } catch { return failure(502, "INVALID_UPSTREAM_RESPONSE"); }
      if (privateRead) {
        if (response.status === 200) {
          try { payload = { data: history ? parseCustomerIntakeHistory(payload, path[2], query.get("after_intake_id") ?? "") : parseReturnOptions(payload, path[2]) }; } catch { return failure(502, "INVALID_UPSTREAM_RESPONSE"); }
        } else {
          const codes: Record<number, string> = { 400: "INVALID_ARGUMENT", 401: "UNAUTHENTICATED", 403: "FORBIDDEN", 404: "NOT_FOUND", 409: "CONFLICT", 429: "RATE_LIMITED", 502: "CARE_UPSTREAM_UNAVAILABLE", 503: "CARE_UPSTREAM_UNAVAILABLE" };
          if (history) delete codes[409];
          const safe = failure(codes[response.status] ? response.status : 502, codes[response.status] ?? "INVALID_UPSTREAM_RESPONSE");
          const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) safe.headers.set("Retry-After", retry);
          return safe;
        }
      }
      const result = NextResponse.json(payload, { status: response.status, headers: { "Cache-Control": "no-store" } });
      const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After", retry);
      return result;
    } catch { return failure(503, "CARE_UPSTREAM_UNAVAILABLE"); }
  });
  if (privateRead && !result.ok) {
    // Auth resolution can fail before our callback; keep the shared Error shape
    // while preserving any session-cookie updates owned by the auth boundary.
    const payload = await result.clone().json();
    if (!payload.requestId) {
      const authCodes = new Set(["AUTH_REQUIRED", "SESSION_EXPIRED", "SESSION_INVALID", "AUTH_PROVIDER_UNAVAILABLE", "AUTH_CONFIGURATION_ERROR"]);
      const safe = failure(result.status, authCodes.has(payload.code) ? payload.code : "AUTH_PROVIDER_UNAVAILABLE");
      for (const cookie of result.headers.getSetCookie()) safe.headers.append("Set-Cookie", cookie);
      return safe;
    }
  }
  result.headers.set("Cache-Control", "no-store");
  return result;
}
