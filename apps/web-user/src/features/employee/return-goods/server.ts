import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { readInspectionJson } from "../care-returns/inspection-model";
import { parseGoodsContext, parseGoodsReceipt, uuid, validGoodsCommand, type GoodsCommand } from "./model";
import { matchesCommand, parseExamination, parseExaminationContext, validExaminationCommand, type ExaminationCommand } from "../return-examination/model";

function failure(status: number, code: string) {
  return NextResponse.json({ code, message: "Chưa xác nhận được thao tác hàng hoàn. Giữ nguyên lệnh gốc để đối soát; không tạo khóa mới.", requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
export async function handleReturnGoods(request: NextRequest, path: string[]) {
  return handleWarehouseReturn(request, path, false);
}
export async function handleReturnExamination(request: NextRequest, path: string[]) {
  return handleWarehouseReturn(request, path, true);
}
async function handleWarehouseReturn(request: NextRequest, path: string[], examination: boolean) {
  if ((examination ? process.env.ADMIN_RETURN_EXAMINATIONS_ENABLED : process.env.ADMIN_RETURN_GOODS_ENABLED) !== "true") return failure(404, "NOT_FOUND");
  if (path.length !== 3 || path[0] !== "requests" || !uuid(path[1]) || path[2] !== (examination ? "examination" : "goods-receipt")
    || request.nextUrl.pathname !== `/api/admin/return-goods/${path.join("/")}` || !["GET", "POST"].includes(request.method)) return failure(404, "NOT_FOUND");
  if (request.url.includes("?")) return failure(400, "INVALID_QUERY");
  const post = request.method === "POST";
  try {
    if (post && request.headers.get("origin") !== publicWebOrigin()) return failure(403, "UNTRUSTED_ORIGIN");
    const session = await requireEmployeeSession(request);
    if (!session.permissions.includes(examination ? "RETURN_GOODS_INSPECTION_VIEW" : "RETURN_GOODS_VIEW") || post && !session.permissions.includes(examination ? "RETURN_GOODS_INSPECT" : "RETURN_GOODS_RECEIVE")) return failure(403, "FORBIDDEN");
    const headers = new Headers({ Accept: "application/json" });
    if (!applyTrustedAuthorization(headers, request)) return failure(401, "AUTH_REQUIRED");
    let body: string | undefined; let command: GoodsCommand | ExaminationCommand | undefined;
    if (post) {
      const key = request.headers.get("idempotency-key") ?? "";
      if (!/^[!-~]{16,128}$/u.test(key) || key.includes(",")) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
      if ((request.headers.get("content-type") ?? "").split(";", 1)[0].trim() !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
      // Read bounded original bytes; strict duplicate-key parsing, no reserialization.
      const reader = request.body?.getReader(); if (!reader) return failure(400, "INVALID_ARGUMENT");
      const chunks: Uint8Array[] = []; let size = 0;
      try { while (true) { const part = await reader.read(); if (part.done) break; size += part.value.length; if (size > 16384) { await reader.cancel(); return failure(413, "REQUEST_TOO_LARGE"); } chunks.push(part.value); } }
      finally { reader.releaseLock(); }
      const bytes = new Uint8Array(size); let offset = 0; for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
      try {
        body = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
        const parsed = await readInspectionJson(new Response(body, { headers: { "Content-Type": "application/json" } }), 16384);
        if (examination ? !validExaminationCommand(parsed) : !validGoodsCommand(parsed)) return failure(400, "INVALID_ARGUMENT"); command = parsed as GoodsCommand | ExaminationCommand;
      } catch { return failure(400, "INVALID_ARGUMENT"); }
      headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
    } else if (request.body) { await request.body.cancel(); return failure(400, "INVALID_ARGUMENT"); }
    const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
    const response = await fetch(`${base}/admin/return-goods-api/${path.join("/")}`, { method: request.method, headers, body, redirect: "manual", cache: "no-store", signal: AbortSignal.timeout(12000) });
    if (!response.ok) {
      await response.body?.cancel();
      const result = failure([400, 401, 403, 404, 409, 413, 415, 429, 503].includes(response.status) ? response.status : 502, "RETURN_GOODS_UPSTREAM_ERROR");
      const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After", retry);
      return result;
    }
    try {
      if (!(response.status === 200 || post && response.status === 201)) { await response.body?.cancel(); return failure(502, "RETURN_GOODS_INVALID_RESPONSE"); }
      const payload = await readInspectionJson(response, 32768);
      const data = examination ? post ? parseExamination(payload, path[1]) : parseExaminationContext(payload, path[1])
        : post ? parseGoodsReceipt(payload, path[1]) : parseGoodsContext(payload, path[1]);
      if (post && examination) {
        if (!matchesCommand(parseExamination({ data }, path[1]), command as ExaminationCommand, session.employee.employeeId)) return failure(502, "RETURN_GOODS_INVALID_RESPONSE");
      } else if (post) {
        const receipt = parseGoodsReceipt({ data }, path[1]);
        const original = command as GoodsCommand;
        if (receipt.received_by !== session.employee.employeeId || receipt.scope_hash !== original.scope_hash
          || receipt.lines.length !== original.lines.length || original.lines.some(l => !receipt.lines.some(r => r.case_line_id === l.case_line_id && r.received_quantity === l.received_quantity))) return failure(502, "RETURN_GOODS_INVALID_RESPONSE");
      }
      return NextResponse.json({ data }, { status: response.status, headers: { "Cache-Control": "no-store" } });
    } catch { return failure(502, "RETURN_GOODS_INVALID_RESPONSE"); }
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return failure(cause.status, cause.code);
    return failure(503, "RETURN_GOODS_UNAVAILABLE");
  }
}
