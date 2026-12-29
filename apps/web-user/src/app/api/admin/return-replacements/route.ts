import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { uuid } from "@/features/employee/return-goods/model";
import { readInspectionJson } from "@/features/employee/care-returns/inspection-model";

const response = (payload: unknown, status = 200) => NextResponse.json(payload, { status, headers: { "Cache-Control": "no-store" } });
const failure = (status: number, code: string) => response({ code, message: "Không xác nhận được thao tác xuất đổi. Hãy tải lại danh sách để đối chiếu.", requestId: crypto.randomUUID(), errors: [] }, status);

async function handle(request: NextRequest) {
  if (process.env.CARE_QA_REPLACEMENTS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (request.url.includes("?")) return failure(400, "INVALID_QUERY");
  const post = request.method === "POST";
  try {
    if (post && request.headers.get("origin") !== publicWebOrigin()) return failure(403, "UNTRUSTED_ORIGIN");
    const session = await requireEmployeeSession(request);
    if (!session.permissions.includes("RETURN_REPLACEMENT_ISSUE")) return failure(403, "FORBIDDEN");
    const headers = new Headers({ Accept: "application/json" });
    if (!applyTrustedAuthorization(headers, request)) return failure(401, "AUTH_REQUIRED");
    let path = "replacements", body: string | undefined;
    let command: { case_id: string; action: string } | undefined;
    if (post) {
      const key = request.headers.get("idempotency-key");
      if (!key || !uuid(key)) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
      if (request.headers.get("content-type") !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
      const raw = await readInspectionJson(new Response(request.body, { headers: { 'Content-Type': 'application/json' } }), 1024).catch(() => null);
      if (!raw || typeof raw !== "object" || !("case_id" in raw) || !uuid(raw.case_id) || !("action" in raw)
          || (raw.action !== "PACK" && raw.action !== "DISPATCH") || Object.keys(raw).length !== 2) return failure(400, "INVALID_ARGUMENT");
      command = { case_id: raw.case_id, action: raw.action };
      path = `cases/${raw.case_id}/replacement`;
      headers.set("Idempotency-Key", key);
      headers.set("Content-Type", "application/json");
      body = JSON.stringify({ action: raw.action });
    }
    const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
    const result = await fetch(`${base}/admin/care-returns-api/${path}`, { method: request.method, headers, body, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(12000) });
    if (result.status !== 200) {
      const upstream = await readInspectionJson(result, 4096).catch(() => null) as { code?: unknown } | null;
      const code = upstream?.code === "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED" ? upstream.code : "REPLACEMENT_UNAVAILABLE";
      return failure([400,401,403,404,409,429,503].includes(result.status) ? result.status : 502, code);
    }
    const data = await readInspectionJson(result, 32768);
    if (!data || typeof data !== "object") throw Error();
    if (command) {
      if (!("action" in data) || data.action !== command.action || !("case_id" in data) || data.case_id !== command.case_id) throw Error();
      return response(command);
    }
    if (!("items" in data) || !Array.isArray(data.items) || data.items.length > 50) throw Error();
    const items = data.items.map(item => {
      if (!uuid(item.case_id) || typeof item.case_number !== "string" || typeof item.sku !== "string" || !["PACK","DISPATCH"].includes(item.next)) throw Error();
      return { case_id: item.case_id, case_number: item.case_number, sku: item.sku, next: item.next };
    });
    return response({ items, total: items.length });
  } catch (error) {
    if (error instanceof EmployeeAuthorizationError) return failure(error.status, error.code);
    return failure(503, "REPLACEMENT_UNAVAILABLE");
  }
}
export { handle as GET, handle as POST };
