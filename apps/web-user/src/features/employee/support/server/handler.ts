import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { parseAdminSupportPath } from "@/features/employee/support/validation";
import { mapCareDetail, mapCareList } from "./mapping";
import { handleMockAdminSupport } from "./mock-handler";
import { careErrorMessage } from "@/features/employee/care-error";

const permissions: Record<string, string> = { claim: "TICKET_CLAIM", release: "TICKET_CLAIM", "internal-notes": "TICKET_NOTE_WRITE", messages: "TICKET_REPLY", transitions: "TICKET_TRANSITION" };
function error(status: number, code: string, message: string) {
  return NextResponse.json({ code, message, requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
export async function handleAdminSupport(request: NextRequest, path: string[]) {
  if (process.env.ADMIN_SUPPORT_API_MODE === "mock") {
    if (process.env.NODE_ENV === "production") return error(503, "CARE_MOCK_FORBIDDEN", "Mock Ticket bị tắt trong production.");
    return handleMockAdminSupport(request, path);
  }
  const route = parseAdminSupportPath(path);
  if (route.kind === "invalid") return error(404, "NOT_FOUND", "Không tìm thấy thao tác Ticket.");
  const mutation = route.kind === "ticket-action";
  if (request.method !== (mutation ? "POST" : "GET")) return error(405, "METHOD_NOT_ALLOWED", "Method không được hỗ trợ.");
  try {
    if (mutation && request.headers.get("origin") !== new URL(publicWebOrigin()).origin) return error(403, "ORIGIN_FORBIDDEN", "Nguồn yêu cầu không hợp lệ.");
    const session = await requireEmployeeSession(request);
    const permission = mutation ? permissions[route.action] : route.kind === "ticket-attachment" ? "TICKET_CONVERSATION_VIEW" : "TICKET_QUEUE_VIEW";
    if (!session.permissions.some(value => value === permission)) return error(403, "PERMISSION_FORBIDDEN", "Thiếu quyền xử lý Ticket.");
    const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
    const headers = new Headers({ Accept: "application/json" });
    applyTrustedAuthorization(headers, request);
    let body: string | undefined;
    if (mutation) {
      const key = request.headers.get("idempotency-key") ?? "";
      if (!/^[!-~]{16,128}$/u.test(key)) return error(400, "IDEMPOTENCY_KEY_REQUIRED", "Thiếu khóa chống gửi trùng.");
      if (!(request.headers.get("content-type") ?? "").startsWith("application/json")) return error(415, "UNSUPPORTED_MEDIA_TYPE", "Chỉ nhận JSON.");
      const reader = request.body?.getReader();
      if (!reader) return error(400, "INVALID_ARGUMENT", "Thiếu nội dung.");
      let size = 0; const chunks: Uint8Array[] = [];
      while (true) { const part = await reader.read(); if (part.done) break; size += part.value.length; if (size > 65536) { await reader.cancel(); return error(413, "REQUEST_TOO_LARGE", "Nội dung quá lớn."); } chunks.push(part.value); }
      const bytes = new Uint8Array(size); let offset = 0; for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
      body = new TextDecoder().decode(bytes);
      try { const value = JSON.parse(body); if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error(); } catch { return error(400, "INVALID_ARGUMENT", "JSON không hợp lệ."); }
      headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
    }
    const suffix = route.kind === "ticket-list" ? "tickets" : `tickets/${encodeURIComponent(route.ticketId)}${route.kind === "ticket-attachment" ? "/attachments/" + route.fileId + "/access" : mutation ? "/" + route.action : ""}`;
    const query = request.nextUrl.search;
    const response = await fetch(`${base}/admin/care-api/${suffix}${query}`, { method: request.method, headers, body, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(12000) });
    if (response.status >= 300 && response.status < 400) return error(502, "CARE_INVALID_RESPONSE", "Upstream chuyển hướng không hợp lệ.");
    if (!(response.headers.get("content-type") ?? "").includes("application/json")) return error(502, "CARE_INVALID_RESPONSE", careErrorMessage(502, "CARE_INVALID_RESPONSE"));
    const payload = await response.json();
    if (!response.ok) {
      const source = payload.error ?? payload;
      // Never forward the upstream message verbatim: it used to surface as
      // the generic English "Unable to process Care request." Map the code
      // to a Vietnamese, cause-specific message instead.
      const code = /^[A-Z][A-Z0-9_]{0,99}$/u.test(source.code ?? "") ? source.code : "CARE_UPSTREAM_ERROR";
      const failure = error(response.status, code, careErrorMessage(response.status, code));
      const retry = response.headers.get("retry-after");
      if (retry && /^[0-9]{1,6}$/u.test(retry)) failure.headers.set("Retry-After", retry);
      return failure;
    }
    const result = mutation || route.kind === "ticket-attachment" ? payload : route.kind === "ticket-list" ? mapCareList(payload) : mapCareDetail(payload, session.permissions);
    return NextResponse.json(result, { status: response.status, headers: { "Cache-Control": "no-store" } });
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return error(cause.status, cause.code, cause.message);
    return error(503, "CARE_UPSTREAM_UNAVAILABLE", "Chưa thể kết nối Care.");
  }
}
