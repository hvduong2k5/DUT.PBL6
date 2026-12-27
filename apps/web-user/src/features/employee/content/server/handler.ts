import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedSessionCookie, getTrustedAccessToken } from "@/lib/auth/server-credential";
import { usesIdentityBff } from "@/lib/auth/oidc-config";

interface UpstreamError { code?: string; message?: string }
class UpstreamHttpError extends Error {
  constructor(readonly status: number, readonly body: UpstreamError = {}) {
    super(body.message || `Admin content upstream returned ${status}`);
  }
}

const ACTION_PERMS: Record<string, string> = {
  submit: "CONTENT_ARTICLE_SUBMIT",
  approve: "CONTENT_ARTICLE_APPROVE",
  reject: "CONTENT_ARTICLE_REJECT",
  publish: "CONTENT_ARTICLE_PUBLISH",
  hide: "CONTENT_ARTICLE_HIDE",
  restore: "CONTENT_ARTICLE_PUBLISH",
};

function err(code: string, message: string, status: number) {
  return NextResponse.json({ code, message, requestId: `BFF-ADMIN-CONTENT-${code}` }, { status });
}

function baseUrl() {
  if (!usesIdentityBff()) return (process.env.IDENTITY_UPSTREAM_URL ?? "").replace(/\/$/u, "");
  return (process.env.ADMIN_API_UPSTREAM_URL ?? "http://127.0.0.1:4030/api/v1").replace(/\/$/u, "");
}

function headers(request: NextRequest) {
  const result = new Headers({ Accept: "application/json" });
  if (!usesIdentityBff()) {
    const token = getTrustedAccessToken(request);
    if (token) result.set("Authorization", `Bearer ${token}`);
    return result;
  }
  applyTrustedSessionCookie(result, request);
  const profile = process.env.NODE_ENV === "production" ? "" : (process.env.ADMIN_MOCK_PROFILE ?? process.env.ADMIN_MOCK_ROLE ?? "SALES_MANAGER");
  if (profile) result.set("X-Admin-Profile", profile);
  return result;
}

function hasPerm(session: { roles: string[]; permissions: string[] }, perm: string) {
  return session.roles.includes("ADMIN") || session.permissions.includes(perm);
}

function requiredPermission(method: string, segments: string[]): string | null {
  // segments: ["articles"] | ["articles", id] | ["articles", id, action]
  if (segments[0] !== "articles") return null;
  if (segments.length === 1) return method === "GET" ? "CONTENT_ARTICLE_VIEW" : method === "POST" ? "CONTENT_ARTICLE_CREATE" : null;
  if (segments.length === 2) return method === "GET" ? "CONTENT_ARTICLE_VIEW" : method === "PATCH" ? "CONTENT_ARTICLE_EDIT" : null;
  if (segments.length === 3 && method === "POST") return ACTION_PERMS[segments[2]] ?? null;
  return null;
}

function allowedMethod(method: string, segments: string[]) {
  if (segments[0] !== "articles") return false;
  if (segments.length === 1) return method === "GET" || method === "POST";
  if (segments.length === 2) return method === "GET" || method === "PATCH";
  if (segments.length === 3) return method === "POST" && Boolean(ACTION_PERMS[segments[2]]);
  return false;
}

async function readJson(request: NextRequest): Promise<unknown> {
  const contentType = request.headers.get("content-type") ?? "";
  if (!contentType.includes("application/json")) return undefined;
  try { return await request.json(); } catch { return undefined; }
}

export async function handleAdminContent(request: NextRequest, segments: string[]): Promise<Response> {
  if (!allowedMethod(request.method, segments)) {
    return err("NOT_FOUND", "Content admin route is not available.", 404);
  }
  let session: Awaited<ReturnType<typeof requireEmployeeSession>>;
  try {
    session = await requireEmployeeSession(request);
  } catch (error) {
    if (error instanceof EmployeeAuthorizationError) return err("SESSION_UNAUTHORIZED", error.message, 401);
    return err("SESSION_UNAUTHORIZED", "Employee session is invalid.", 401);
  }

  const permission = requiredPermission(request.method, segments);
  if (!permission) return err("NOT_FOUND", "Content admin route is not available.", 404);
  if (!hasPerm({ roles: session.roles, permissions: session.permissions as string[] }, permission)) {
    return err("FORBIDDEN", "Bạn không có quyền thực hiện thao tác nội dung này.", 403);
  }

  const upstreamPath = ["admin", ...segments].map((p) => encodeURIComponent(p)).join("/");
  const qs = request.nextUrl.searchParams.toString();
  const url = `${baseUrl()}/${upstreamPath}${qs ? `?${qs}` : ""}`;
  const reqHeaders = headers(request);
  let body: string | undefined;
  if (request.method === "POST" || request.method === "PATCH") {
    const payload = await readJson(request);
    if (payload === undefined) return err("BAD_REQUEST", "JSON body is required.", 400);
    body = JSON.stringify(payload);
    reqHeaders.set("Content-Type", "application/json");
    const idempotencyKey = request.headers.get("idempotency-key");
    if (idempotencyKey) reqHeaders.set("Idempotency-Key", idempotencyKey);
  }

  try {
    const upstream = await fetch(url, { method: request.method, headers: reqHeaders, body, cache: "no-store", redirect: "manual" });
    const contentType = upstream.headers.get("content-type") ?? "";
    const payload = contentType.includes("application/json") ? await upstream.json().catch(() => ({})) : {};
    if (!upstream.ok) {
      const e = (payload && typeof payload === "object" ? payload : {}) as UpstreamError;
      return NextResponse.json({
        code: e.code ?? "CONTENT_UPSTREAM_ERROR",
        message: e.message ?? "Không thể xử lý yêu cầu nội dung.",
        requestId: `BFF-ADMIN-CONTENT-${upstream.status}`,
      }, { status: upstream.status });
    }
    return NextResponse.json(payload, { status: upstream.status });
  } catch (error) {
    if (error instanceof UpstreamHttpError) return err(error.body.code ?? "CONTENT_UPSTREAM_ERROR", error.message, error.status);
    return err("CONTENT_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ nội dung.", 503);
  }
}
