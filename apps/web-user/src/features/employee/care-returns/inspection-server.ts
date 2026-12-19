import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { caseIdPattern } from "./model";
import { parseInspectionReceipt, readInspectionJson, validInspectionCommand } from "./inspection-model";

function failure(status: number, code: string) {
  return NextResponse.json({ code, message: "Không xác nhận được đăng ký kiểm nhận. Giữ nguyên yêu cầu gốc để đối soát.", requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
export async function handleStaffInspection(request: NextRequest, path: string[]) {
  if (process.env.ADMIN_CARE_RETURNS_ENABLED !== "true" || process.env.ADMIN_CARE_INSPECTION_REQUESTS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (path.length !== 3 || path[0] !== "cases" || !caseIdPattern.test(path[1]) || path[2] !== "inspection-request"
    || request.nextUrl.pathname !== `/api/admin/care-returns/${path.join("/")}` || !["GET", "POST"].includes(request.method)) return failure(404, "NOT_FOUND");
  if (request.url.includes("?")) return failure(400, "INVALID_QUERY");
  const mutation = request.method === "POST";
  if (mutation) {
    let origin: string; try { origin = publicWebOrigin(); } catch { return failure(503, "CARE_UPSTREAM_UNAVAILABLE"); }
    if (request.headers.get("origin") !== origin) return failure(403, "UNTRUSTED_ORIGIN");
  }
  try {
    const session = await requireEmployeeSession(request);
    if (!session.permissions.includes("RETURN_CASE_VIEW") || mutation && !session.permissions.includes("RETURN_CASE_REVIEW")) return failure(403, "FORBIDDEN");
    const headers = new Headers({ Accept: "application/json" });
    if (!applyTrustedAuthorization(headers, request)) return failure(401, "AUTH_REQUIRED");
    let body: string | undefined; let decision: string | undefined;
    if (mutation) {
      const key = request.headers.get("idempotency-key") ?? "";
      if (!/^[!-~]{16,128}$/u.test(key) || key.includes(",")) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
      if ((request.headers.get("content-type") ?? "").split(";", 1)[0].trim() !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
      // Preserve the original UTF-8 bytes, including harmless whitespace, after strict validation.
      const raw = request.body?.getReader(); if (!raw) return failure(400, "INVALID_ARGUMENT");
      const chunks: Uint8Array[] = []; let size = 0;
      try { while (true) { const part = await raw.read(); if (part.done) break; size += part.value.length; if (size > 2048) { await raw.cancel(); return failure(413, "REQUEST_TOO_LARGE"); } chunks.push(part.value); } }
      finally { raw.releaseLock(); }
      const bytes = new Uint8Array(size); let offset = 0; for (const part of chunks) { bytes.set(part, offset); offset += part.length; }
      try {
        body = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
        const parsed = await readInspectionJson(new Response(body, { headers: { "Content-Type": "application/json" } }), 2048);
        if (!validInspectionCommand(parsed)) return failure(400, "INVALID_ARGUMENT"); decision = parsed.decision_id;
      } catch { return failure(400, "INVALID_ARGUMENT"); }
      headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
    } else if (request.body) { await request.body.cancel(); return failure(400, "INVALID_ARGUMENT"); }
    const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
    const response = await fetch(`${base}/admin/care-returns-api/${path.join("/")}`, { method: request.method, headers, body, redirect: "manual", cache: "no-store", signal: AbortSignal.timeout(12000) });
    let result: NextResponse;
    if (response.status >= 300 && response.status < 400) { await response.body?.cancel(); return failure(502, "CARE_INVALID_RESPONSE"); }
    let payload: unknown;
    try { payload = await readInspectionJson(response); } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    if (response.ok) {
      try {
        if (response.status !== 200 && (!mutation || response.status !== 201)) return failure(502, "CARE_INVALID_RESPONSE");
        const data = parseInspectionReceipt(payload, path[1], decision);
        result = NextResponse.json({ data }, { status: response.status, headers: { "Cache-Control": "no-store" } });
      } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    } else {
      const code = payload && typeof payload === "object" && "code" in payload && typeof payload.code === "string" && /^[A-Z][A-Z0-9_]{0,99}$/u.test(payload.code) ? payload.code : "CARE_UPSTREAM_ERROR";
      result = failure(response.status, code);
    }
    const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After", retry);
    return result;
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return failure(cause.status, cause.code);
    return failure(503, "CARE_UPSTREAM_UNAVAILABLE");
  }
}
