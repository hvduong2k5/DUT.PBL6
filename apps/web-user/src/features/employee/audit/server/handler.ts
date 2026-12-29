import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { readAccessTokenCookie } from "@/lib/auth/access-token-cookie";
import { readBoundedText } from "@/lib/server/read-bounded-text";
import { gatewayUpstreamUrl } from "@/lib/upstream";
import { canViewGlobalAudit } from "@/features/employee/audit/access";
import type { AuditEntryDetail, AuditEntrySummary, AuditIntegrityResult, AuditListResult, AuditOutcome } from "@/features/employee/audit/types";

const MAX_UPSTREAM_BYTES = 1024 * 1024;
const MAX_STATE_BYTES = 64 * 1024;
const DEFAULT_LIMIT = 25;
const MAX_LIMIT = 100;
const MAX_OFFSET = 999_999_999;

const EVENT_ID = /^[A-Za-z0-9._:-]{1,200}$/u;
const ENTITY_TYPE = /^[A-Za-z0-9._:-]{1,100}$/u;
const ENTITY_ID = /^[A-Za-z0-9._:@#/-]{1,200}$/u;
const FILTER_TEXT = /^[\p{L}\p{N} ._@:/#+-]{1,200}$/u;
const DATE_INPUT = /^\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2}(?::\d{2}(?:\.\d{1,3})?)?(?:Z|[+-]\d{2}:\d{2})?)?$/u;
const HASH = /^[0-9a-f]{64}$/iu;
const OUTCOMES: readonly AuditOutcome[] = ["SUCCESS", "DENIED", "FAILED"];

const SUMMARY_COLUMNS = "event_id,spec_version,event_type,source,subject,occurred_at,received_at,traceparent,actor_id,actor_role,ip_address,action,outcome,entity_type,entity_id,change_reason,request_id,sequence,prev_entity_hash,current_entity_hash";
const DETAIL_COLUMNS = `${SUMMARY_COLUMNS},before_state,after_state`;

type AuditRoute =
  | { kind: "list" }
  | { kind: "detail"; eventId: string }
  | { kind: "history"; entityType: string; entityId: string }
  | { kind: "integrity" };

interface AuditQuery {
  from?: string;
  to?: string;
  actor?: string;
  action?: string;
  outcome?: AuditOutcome;
  entityType?: string;
  entityId?: string;
  source?: string;
  requestId?: string;
  limit: number;
  offset: number;
}

export type AuditQueryResult = { ok: true; query: AuditQuery } | { ok: false; message: string };

export function parseAuditRoute(method: string, segments: string[]): AuditRoute | undefined {
  if (method !== "GET") return undefined;
  if (segments.length === 0) return { kind: "list" };
  if (segments.length === 1 && segments[0] === "integrity") return { kind: "integrity" };
  if (segments.length === 2 && segments[0] === "events" && EVENT_ID.test(segments[1])) return { kind: "detail", eventId: segments[1] };
  if (segments.length === 3 && segments[0] === "entities" && ENTITY_TYPE.test(segments[1]) && ENTITY_ID.test(segments[2])) {
    return { kind: "history", entityType: segments[1], entityId: segments[2] };
  }
  return undefined;
}

function readText(params: URLSearchParams, name: string, pattern: RegExp, maxLength: number, required = false): { ok: true; value?: string } | { ok: false; message: string } {
  const raw = params.get(name);
  if (raw === null) {
    return required ? { ok: false, message: `Thiếu tham số ${name}.` } : { ok: true };
  }
  const value = raw.trim();
  if (!value || value.length > maxLength || !pattern.test(value)) return { ok: false, message: `Tham số ${name} không hợp lệ.` };
  return { ok: true, value };
}

function readDate(params: URLSearchParams, name: string): { ok: true; value?: string } | { ok: false; message: string } {
  const raw = params.get(name);
  if (raw === null) return { ok: true };
  const value = raw.trim();
  if (!DATE_INPUT.test(value)) return { ok: false, message: `Tham số ${name} phải là thời gian ISO-8601.` };
  const millis = Date.parse(value);
  if (!Number.isFinite(millis)) return { ok: false, message: `Tham số ${name} phải là thời gian hợp lệ.` };
  return { ok: true, value: new Date(millis).toISOString() };
}

export function parseAuditQuery(route: AuditRoute, params: URLSearchParams): AuditQueryResult {
  const allowed = route.kind === "list"
    ? new Set(["from", "to", "actor", "action", "outcome", "entityType", "entityId", "source", "requestId", "limit", "offset"])
    : route.kind === "history"
      ? new Set(["from", "to", "limit", "offset"])
      : route.kind === "integrity"
        ? new Set(["entityType", "entityId"])
        : new Set<string>();

  for (const key of new Set(params.keys())) {
    if (!allowed.has(key)) return { ok: false, message: `Tham số ${key} không được hỗ trợ.` };
    if (params.getAll(key).length !== 1) return { ok: false, message: `Tham số ${key} chỉ được gửi một lần.` };
  }

  let limit = DEFAULT_LIMIT;
  const rawLimit = params.get("limit");
  if (rawLimit !== null) {
    if (!/^[1-9][0-9]{0,2}$/u.test(rawLimit) || Number(rawLimit) > MAX_LIMIT) return { ok: false, message: `Tham số limit phải từ 1 đến ${MAX_LIMIT}.` };
    limit = Number(rawLimit);
  }
  let offset = 0;
  const rawOffset = params.get("offset");
  if (rawOffset !== null) {
    if (!/^(0|[1-9][0-9]{0,8})$/u.test(rawOffset) || Number(rawOffset) > MAX_OFFSET) return { ok: false, message: "Tham số offset không hợp lệ." };
    offset = Number(rawOffset);
  }

  const from = readDate(params, "from");
  if (!from.ok) return from;
  const to = readDate(params, "to");
  if (!to.ok) return to;
  if (from.value && to.value && Date.parse(from.value) > Date.parse(to.value)) return { ok: false, message: "Khoảng thời gian không hợp lệ: from phải trước to." };

  if (route.kind === "detail") return { ok: true, query: { limit, offset } };

  const entityType = readText(params, "entityType", ENTITY_TYPE, 100, route.kind === "integrity");
  if (!entityType.ok) return entityType;
  const entityId = readText(params, "entityId", ENTITY_ID, 200, route.kind === "integrity");
  if (!entityId.ok) return entityId;

  if (route.kind === "integrity") {
    return { ok: true, query: { entityType: entityType.value, entityId: entityId.value, limit, offset } };
  }

  const actor = readText(params, "actor", FILTER_TEXT, 200);
  if (!actor.ok) return actor;
  const action = readText(params, "action", FILTER_TEXT, 200);
  if (!action.ok) return action;
  const source = readText(params, "source", FILTER_TEXT, 200);
  if (!source.ok) return source;
  const requestId = readText(params, "requestId", FILTER_TEXT, 200);
  if (!requestId.ok) return requestId;

  let outcome: AuditOutcome | undefined;
  const rawOutcome = params.get("outcome");
  if (rawOutcome !== null) {
    if (!OUTCOMES.includes(rawOutcome as AuditOutcome)) return { ok: false, message: "Tham số outcome phải là SUCCESS, DENIED hoặc FAILED." };
    outcome = rawOutcome as AuditOutcome;
  }

  return {
    ok: true,
    query: {
      ...(from.value ? { from: from.value } : {}),
      ...(to.value ? { to: to.value } : {}),
      ...(actor.value ? { actor: actor.value } : {}),
      ...(action.value ? { action: action.value } : {}),
      ...(outcome ? { outcome } : {}),
      ...(entityType.value ? { entityType: entityType.value } : {}),
      ...(entityId.value ? { entityId: entityId.value } : {}),
      ...(source.value ? { source: source.value } : {}),
      ...(requestId.value ? { requestId: requestId.value } : {}),
      limit,
      offset
    }
  };
}

function auditReadApiUrl(): string | undefined {
  // One shared gateway env configures the whole web app: the audit mount is
  // derived from the gateway root (no audit-specific upstream variable).
  const raw = `${gatewayUpstreamUrl()}/audit`;
  try {
    const url = new URL(raw);
    if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username || url.password || url.search || url.hash) return undefined;
    return url.toString().replace(/\/+$/u, "");
  } catch {
    return undefined;
  }
}

function upstreamUrl(base: string, route: AuditRoute, query: AuditQuery): string {
  const url = new URL(`${base}${route.kind === "integrity" ? "/rpc/integrity" : "/audit_entries"}`);
  const params = url.searchParams;
  if (route.kind === "integrity") {
    params.set("p_entity_type", query.entityType ?? "");
    params.set("p_entity_id", query.entityId ?? "");
    return url.toString();
  }
  params.set("select", route.kind === "detail" ? DETAIL_COLUMNS : SUMMARY_COLUMNS);
  if (route.kind === "detail") {
    params.set("event_id", `eq.${route.eventId}`);
    params.set("limit", "1");
    return url.toString();
  }
  if (query.from && query.to) params.set("and", `(occurred_at.gte.${query.from},occurred_at.lte.${query.to})`);
  else if (query.from) params.set("occurred_at", `gte.${query.from}`);
  else if (query.to) params.set("occurred_at", `lte.${query.to}`);
  if (route.kind === "history") {
    params.set("entity_type", `eq.${route.entityType}`);
    params.set("entity_id", `eq.${route.entityId}`);
    params.set("order", "sequence.asc");
  } else {
    if (query.actor) params.set("actor_id", `eq.${query.actor}`);
    if (query.action) params.set("action", `eq.${query.action}`);
    if (query.outcome) params.set("outcome", `eq.${query.outcome}`);
    if (query.entityType) params.set("entity_type", `eq.${query.entityType}`);
    if (query.entityId) params.set("entity_id", `eq.${query.entityId}`);
    if (query.source) params.set("source", `eq.${query.source}`);
    if (query.requestId) params.set("request_id", `eq.${query.requestId}`);
    params.set("order", "occurred_at.desc");
  }
  // Fetch one extra row so the caller can detect another page without a count query.
  params.set("limit", String(query.limit + 1));
  params.set("offset", String(query.offset));
  return url.toString();
}

function fail(status: number, code: string, message: string, requestId = crypto.randomUUID()) {
  return NextResponse.json({ code, message, requestId }, { status, headers: { "Cache-Control": "no-store", "X-Request-Id": requestId } });
}

function record(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : undefined;
}

function text(value: unknown, maxLength: number): string | undefined {
  return typeof value === "string" && value.length > 0 && value.length <= maxLength ? value : undefined;
}

function nullableText(value: unknown, maxLength: number): string | null | undefined {
  if (value === null) return null;
  if (value === "") return null;
  return text(value, maxLength);
}

function timestamp(value: unknown): string | undefined {
  const parsed = text(value, 40);
  return parsed && Number.isFinite(Date.parse(parsed)) ? parsed : undefined;
}

function nullableHash(value: unknown): string | null | undefined {
  if (value === null) return null;
  const parsed = text(value, 64);
  return parsed && HASH.test(parsed) ? parsed.toLocaleLowerCase("en") : undefined;
}

function nullableOutcome(value: unknown): AuditOutcome | null | undefined {
  if (value === null) return null;
  return OUTCOMES.includes(value as AuditOutcome) ? value as AuditOutcome : undefined;
}

function nullableSequence(value: unknown): number | null | undefined {
  if (value === null) return null;
  return Number.isSafeInteger(value) && Number(value) >= 0 ? Number(value) : undefined;
}

function state(value: unknown): Record<string, unknown> | null | undefined {
  if (value === null) return null;
  const source = record(value);
  if (!source) return undefined;
  try {
    if (JSON.stringify(source).length > MAX_STATE_BYTES) return undefined;
  } catch {
    return undefined;
  }
  return source;
}

function summary(row: unknown): AuditEntrySummary | undefined {
  const source = record(row);
  if (!source) return undefined;
  const eventId = text(source.event_id, 200);
  const occurredAt = timestamp(source.occurred_at);
  const actorId = text(source.actor_id, 200);
  const action = text(source.action, 200);
  const entityType = text(source.entity_type, 100);
  const entityId = text(source.entity_id, 200);
  const auditSource = text(source.source, 500);
  const actorRole = nullableText(source.actor_role, 200);
  const outcome = nullableOutcome(source.outcome);
  const requestId = nullableText(source.request_id, 200);
  const changeReason = nullableText(source.change_reason, 2000);
  const sequence = nullableSequence(source.sequence);
  if (!eventId || !occurredAt || !actorId || !action || !entityType || !entityId || !auditSource) return undefined;
  if (actorRole === undefined || outcome === undefined || requestId === undefined || changeReason === undefined || sequence === undefined) return undefined;
  return { eventId, occurredAt, actorId, actorRole, action, outcome, entityType, entityId, source: auditSource, requestId, changeReason, sequence };
}

function detail(row: unknown): AuditEntryDetail | undefined {
  const base = summary(row);
  const source = record(row);
  if (!base || !source) return undefined;
  const specVersion = text(source.spec_version, 20);
  const eventType = text(source.event_type, 100);
  const subject = text(source.subject, 500);
  const receivedAt = timestamp(source.received_at);
  const traceparent = nullableText(source.traceparent, 128);
  const ipAddress = nullableText(source.ip_address, 64);
  const beforeState = state(source.before_state);
  const afterState = state(source.after_state);
  const prevEntityHash = nullableHash(source.prev_entity_hash);
  const currentEntityHash = nullableHash(source.current_entity_hash);
  if (!specVersion || !eventType || !subject || !receivedAt) return undefined;
  if (eventType !== "vn.omama.audit.record.v1") return undefined;
  if (traceparent === undefined || ipAddress === undefined || beforeState === undefined || afterState === undefined) return undefined;
  if (prevEntityHash === undefined || currentEntityHash === undefined) return undefined;
  return { ...base, specVersion, eventType, subject, receivedAt, traceparent, ipAddress, beforeState, afterState, prevEntityHash, currentEntityHash };
}

function projectArray<T>(value: unknown, project: (row: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const result: T[] = [];
  for (const row of value) {
    const item = project(row);
    if (!item) return undefined;
    result.push(item);
  }
  return result;
}

function projectPage(value: unknown, limit: number, offset: number): AuditListResult | undefined {
  const rows = projectArray(value, summary);
  if (!rows) return undefined;
  return { items: rows.slice(0, limit), limit, offset, hasMore: rows.length > limit };
}

function projectIntegrity(value: unknown): AuditIntegrityResult | undefined {
  const source = record(value);
  if (!source || typeof source.ok !== "boolean") return undefined;
  if (source.ok) return { ok: true };
  const brokenAtSequence = source.brokenAtSequence;
  if (!Number.isSafeInteger(brokenAtSequence) || Number(brokenAtSequence) < 0) return undefined;
  const expectedPrevHash = nullableHash(source.expectedPrevHash);
  const actualPrevHash = nullableHash(source.actualPrevHash);
  if (expectedPrevHash === undefined || actualPrevHash === undefined) return undefined;
  return { ok: false, brokenAtSequence: Number(brokenAtSequence), expectedPrevHash, actualPrevHash };
}

function jsonResponse(payload: unknown) {
  return NextResponse.json(payload, { headers: { "Cache-Control": "no-store" } });
}


// The employee session above is already verified with Identity, so a token
// PostgREST rejects is not an expired login: it is almost always the missing
// pg_role=audit_reader claim (Keycloak mapper / permission resync not done
// yet). Reporting 401 here sent staff into a re-login loop that could never
// fix the claim, so surface it as a configuration error instead.
function jwtPgRole(token: string): string | undefined {
  const parts = token.split(".");
  if (parts.length !== 3) return undefined;
  try {
    const payload = JSON.parse(Buffer.from(parts[1], "base64url").toString("utf8")) as Record<string, unknown>;
    return typeof payload.pg_role === "string" ? payload.pg_role : "";
  } catch {
    return undefined;
  }
}

const AUDIT_CLAIM_MESSAGE = "Tài khoản đã đăng nhập nhưng token chưa có quyền đọc nhật ký kiểm toán (thiếu claim pg_role). Cần cấu hình mapper pg_role trong Keycloak và đồng bộ lại quyền, đăng nhập lại không tự khắc phục được.";

export async function handleAudit(request: NextRequest, segments: string[]) {
  const route = parseAuditRoute(request.method, segments);
  if (!route) return fail(404, "NOT_FOUND", "Không có thao tác nhật ký kiểm toán này.");
  const parsed = parseAuditQuery(route, request.nextUrl.searchParams);
  if (!parsed.ok) return fail(400, "INVALID_ARGUMENT", parsed.message);
  const query = parsed.query;

  try {
    const session = await requireEmployeeSession(request);
    if (!canViewGlobalAudit(session)) {
      return fail(403, "PERMISSION_DENIED", "Bạn cần quyền AUDIT_VIEW với phạm vi GLOBAL để xem nhật ký kiểm toán.");
    }
    const token = readAccessTokenCookie(request.cookies);
    if (!token) {
      return fail(503, "AUDIT_AUTH_UNAVAILABLE", "Phiên hiện tại không có token truy cập cho dịch vụ kiểm toán. Vui lòng đăng nhập lại bằng SSO.");
    }
    const pgRole = jwtPgRole(token);
    if (pgRole !== undefined && pgRole !== "audit_reader") {
      return fail(503, "AUDIT_PG_ROLE_MISSING", AUDIT_CLAIM_MESSAGE);
    }
    const base = auditReadApiUrl();
    if (!base) return fail(503, "AUDIT_UPSTREAM_UNAVAILABLE", "Chưa cấu hình dịch vụ đọc nhật ký kiểm toán.");

    const headers = new Headers({ Accept: "application/json", Authorization: `Bearer ${token}` });
    let upstream: Response;
    try {
      upstream = await fetch(upstreamUrl(base, route, query), { headers, cache: "no-store", redirect: "manual", signal: AbortSignal.timeout(9000) });
    } catch {
      return fail(503, "AUDIT_UPSTREAM_UNAVAILABLE", "Dịch vụ kiểm toán đang gián đoạn; vui lòng thử lại sau.");
    }
    if (upstream.status >= 300 && upstream.status < 400) return fail(503, "AUDIT_UPSTREAM_UNAVAILABLE", "Dịch vụ kiểm toán phản hồi chuyển hướng không hợp lệ.");
    if (upstream.status === 401) return fail(503, "AUDIT_PG_ROLE_MISSING", AUDIT_CLAIM_MESSAGE);
    if (upstream.status === 403) return fail(403, "PERMISSION_DENIED", "Dịch vụ kiểm toán từ chối quyền đọc của phiên hiện tại.");
    if (upstream.status === 404) return fail(404, "AUDIT_EVENT_NOT_FOUND", "Không tìm thấy sự kiện kiểm toán.");
    if (!upstream.ok) {
      return upstream.status >= 500
        ? fail(503, "AUDIT_UPSTREAM_UNAVAILABLE", "Dịch vụ kiểm toán đang gián đoạn; vui lòng thử lại sau.")
        : fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
    }
    if (!(upstream.headers.get("content-type") ?? "").includes("application/json")) {
      return fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
    }
    let payload: unknown;
    try {
      payload = JSON.parse(await readBoundedText(upstream.body, MAX_UPSTREAM_BYTES));
    } catch {
      return fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
    }

    if (route.kind === "list" || route.kind === "history") {
      const result = projectPage(payload, query.limit, query.offset);
      return result ? jsonResponse(result) : fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
    }
    if (route.kind === "detail") {
      if (Array.isArray(payload) && payload.length === 0) return fail(404, "AUDIT_EVENT_NOT_FOUND", "Không tìm thấy sự kiện kiểm toán.");
      const rows = projectArray(payload, detail);
      if (!rows || rows.length !== 1) return fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
      return jsonResponse({ item: rows[0] });
    }
    const result = projectIntegrity(payload);
    return result ? jsonResponse(result) : fail(502, "AUDIT_INVALID_RESPONSE", "Phản hồi từ dịch vụ kiểm toán chưa hợp lệ.");
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return fail(cause.status, cause.code, cause.message);
    return fail(503, "AUDIT_UPSTREAM_UNAVAILABLE", "Dịch vụ kiểm toán đang gián đoạn; vui lòng thử lại sau.");
  }
}
