import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { actionPermission, caseIdPattern, needsWaiver, parseAction, returnStatuses } from "./model";
import { parseShipmentStatus } from "./shipment-model";
import { parseIntakeCommand, parseIntakeStatus } from "./intake-model";
import { parsePickupJson, parsePickupStatus, validPickupCommand } from "./pickup-model";
import { handleStaffInspection } from "./inspection-server";
import { handleStaffCustody } from "./custody-server";
import { handleStaffExamination } from "./examination-server";
import { handleStaffDisposal } from "./disposal-server";
import { handleStaffRefund } from "./refund-server";
import { careErrorMessage } from "@/features/employee/care-error";

function failure(status: number, code: string) {
  return NextResponse.json({ code, message: careErrorMessage(status, code), requestId: crypto.randomUUID(), errors: [] }, { status, headers: { "Cache-Control": "no-store" } });
}
async function boundedText(stream: ReadableStream<Uint8Array> | null, limit: number) {
  if (!stream) throw new Error("missing body");
  const reader = stream.getReader(); const chunks: Uint8Array[] = []; let size = 0;
  while (true) { const part = await reader.read(); if (part.done) break; size += part.value.length; if (size > limit) { await reader.cancel(); throw new RangeError("limit"); } chunks.push(part.value); }
  const bytes = new Uint8Array(size); let offset = 0;
  for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
}
export async function handleStaffCareReturns(request: NextRequest, path: string[]) {
  if (process.env.ADMIN_CARE_RETURNS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (path[0] === "cases" && path.length === 3 && path[2] === "examination") return handleStaffExamination(request, path);
  if (path[0] === "cases" && path.length === 3 && path[2] === "disposal") return handleStaffDisposal(request, path);
  if (path[0] === "cases" && path.length === 3 && path[2] === "refund") return handleStaffRefund(request, path);
  if (path[0] === "cases" && path.length === 3 && path[2] === "custody") return handleStaffCustody(request, path);
  if (path[0] === "cases" && path.length === 3 && path[2] === "inspection-request") return handleStaffInspection(request, path);
  const list = path.length === 1 && path[0] === "cases";
  const detail = path[0] === "cases" && path.length === 2 && caseIdPattern.test(path[1]);
  const action = path[0] === "cases" && path.length === 3 && caseIdPattern.test(path[1]) && path[2] === "actions";
  const evidence = path[0] === "cases" && path.length === 5 && caseIdPattern.test(path[1]) && path[2] === "evidence" && caseIdPattern.test(path[3]) && path[4] === "access";
  const shipment = path[0] === "cases" && path.length === 3 && caseIdPattern.test(path[1]) && path[2] === "reverse-shipment";
  const intake = path[0] === "intakes" && caseIdPattern.test(path[1] ?? "") && path[2] === "cancellation" && (path.length === 3 || path.length === 4 && path[3] === "retry");
  if (intake && process.env.ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED !== "true") return failure(404, "NOT_FOUND");
  const pickup = path[0] === "cases" && caseIdPattern.test(path[1] ?? "") && path[2] === "pickup-recovery" && (path.length === 3 || path.length === 4 && path[3] === "retry");
  if (pickup && process.env.ADMIN_CARE_PICKUP_RECOVERY_ENABLED !== "true") return failure(404, "NOT_FOUND");
  if (!(request.method === "GET" && (list || detail || evidence || shipment || (intake || pickup) && path.length === 3) || request.method === "POST" && (action || intake || pickup && path.length === 4))) return failure(404, "NOT_FOUND");
  const mutation = request.method === "POST";
  if (mutation && request.headers.get("origin") !== new URL(publicWebOrigin()).origin) return failure(403, "UNTRUSTED_ORIGIN");
  const names = new Set<string>();
  for (const [name, value] of request.nextUrl.searchParams) {
    if (!list || names.has(name)) return failure(400, "INVALID_QUERY"); names.add(name);
    if (name === "page" && /^[1-9][0-9]{0,3}$/u.test(value)) continue;
    if (name === "pageSize" && /^[1-9][0-9]{0,2}$/u.test(value) && Number(value) <= 100) continue;
    if (name === "status" && (returnStatuses as readonly string[]).includes(value)) continue;
    return failure(400, "INVALID_QUERY");
  }
  try {
    const session = await requireEmployeeSession(request);
    if (!session.permissions.includes("RETURN_CASE_VIEW")) return failure(403, "FORBIDDEN");
    if (evidence && !session.permissions.includes("RETURN_EVIDENCE_VIEW")) return failure(403, "FORBIDDEN");
    const headers = new Headers({ Accept: "application/json" });
    if (!applyTrustedAuthorization(headers, request)) return failure(401, "AUTH_REQUIRED");
    let body: string | undefined;
    if (mutation) {
      if (intake && !session.permissions.includes("RETURN_CASE_REVIEW")) return failure(403, "FORBIDDEN");
      if (pickup && !session.permissions.includes("RETURN_CASE_DECIDE")) return failure(403, "FORBIDDEN");
      const key = request.headers.get("idempotency-key") ?? "";
      if (!/^[!-~]{16,128}$/u.test(key) || key.includes(",")) return failure(400, "IDEMPOTENCY_KEY_REQUIRED");
      if ((request.headers.get("content-type") ?? "").split(";", 1)[0].trim() !== "application/json") return failure(415, "UNSUPPORTED_MEDIA_TYPE");
      try {
        body = await boundedText(request.body, intake || pickup ? 8192 : 65536);
        if (pickup) {
          if (!validPickupCommand(parsePickupJson(body))) return failure(400, "INVALID_ARGUMENT");
        } else if (intake) {
          if (!parseIntakeCommand(JSON.parse(body), path.length === 4)) return failure(400, "INVALID_ARGUMENT");
        } else {
          const parsed = parseAction(JSON.parse(body)); if (!parsed) return failure(400, "INVALID_ARGUMENT");
          if (!session.permissions.includes(actionPermission(parsed)) || needsWaiver(parsed) && !session.permissions.includes("RETURN_CASE_REFUND_WITHOUT_RETURN")) return failure(403, "FORBIDDEN");
        }
      } catch (cause) { return failure(cause instanceof RangeError ? 413 : 400, "INVALID_ARGUMENT"); }
      headers.set("Content-Type", "application/json"); headers.set("Idempotency-Key", key);
    }
    const base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/$/u, "");
    const response = await fetch(`${base}/admin/care-returns-api/${path.join("/")}${request.nextUrl.search}`, { method: request.method, headers, body, redirect: "manual", cache: "no-store", signal: AbortSignal.timeout(12000) });
    if (response.status >= 300 && response.status < 400 || (response.headers.get("content-type") ?? "").split(";", 1)[0].trim() !== "application/json") return failure(502, "CARE_INVALID_RESPONSE");
    let payload;
    try { const text = await boundedText(response.body, 1 << 20); payload = pickup ? parsePickupJson(text) : JSON.parse(text); if (!payload || typeof payload !== "object" || Array.isArray(payload)) throw new Error(); } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    if (shipment && response.ok) {
      try {
        if (response.status !== 200) return failure(502, "CARE_INVALID_RESPONSE");
        payload = { data: parseShipmentStatus(payload) };
      } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    }
    if (intake && response.ok) {
      try {
        const data = parseIntakeStatus(payload, path[1]);
        if (response.status !== (!mutation || data.status === "CONFIRMED" ? 200 : 202)) return failure(502, "CARE_INVALID_RESPONSE");
        payload = { data };
      } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    }
    if (pickup && response.ok) {
      try {
        const data = parsePickupStatus(payload, path[1]);
        if (response.status !== (!mutation || data.status === "CONFIRMED" ? 200 : 202)) return failure(502, "CARE_INVALID_RESPONSE");
        payload = { data };
      } catch { return failure(502, "CARE_INVALID_RESPONSE"); }
    }
    const result = response.ok ? NextResponse.json(payload, { status: response.status, headers: { "Cache-Control": "no-store" } }) : failure(response.status, /^[A-Z][A-Z0-9_]{0,99}$/u.test(payload.code ?? "") ? payload.code : "CARE_UPSTREAM_ERROR");
    const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) result.headers.set("Retry-After", retry);
    return result;
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return failure(cause.status, cause.code);
    return failure(503, "CARE_UPSTREAM_UNAVAILABLE");
  }
}
