import { NextRequest, NextResponse } from "next/server";
import { hasTrustedOrigin } from "./request-origin";
import { identityBase } from "./owner-bff";
import { gatewayUpstreamUrl } from "../upstream";

// Registration creates Identity only; Customer provisioning is asynchronous.
// Returning users always log in through PKCE. Right after a successful
// registration the caller may ask for an auto-session (registerAutoSession),
// which asks Identity for a password-exchange session server-to-server and
// stores only the opaque session id in the browser cookie.
export async function registerIdentity(request: NextRequest) {
  if (!hasTrustedOrigin(request)) return NextResponse.json({ code: "ORIGIN_NOT_ALLOWED" }, { status: 403 });
  const body = await request.json().catch(() => null);
  const key = request.headers.get("idempotency-key") ?? "";
  if (!body || typeof body.email !== "string" || typeof body.firstName !== "string" || typeof body.lastName !== "string" || typeof body.password !== "string" || !/^[A-Za-z0-9_-]{16,128}$/u.test(key)) {
    return NextResponse.json({ code: "INVALID_REGISTRATION", message: "Vui lòng kiểm tra thông tin đăng ký." }, { status: 400 });
  }
  // The public registration endpoint lives at the gateway root, not under
  // the identity customer-api mount (ADR-002): in OIDC mode the previous
  // customer-core base produced …/customer-api/public/customer-registrations
  // and identity answered 401, so nobody could register (F-12).
  const base = gatewayUpstreamUrl();
  const response = await fetch(`${base}/public/customer-registrations`, {
    method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": key },
    body: JSON.stringify({ email: body.email, firstName: body.firstName, lastName: body.lastName, rawPassword: body.password, idempotencyKey: key }),
    cache: "no-store", redirect: "error", signal: AbortSignal.timeout(15000)
  });
  const payload = await response.json().catch(() => null);
  if (!response.ok || payload?.success !== true || !["ACTIVE", "COMPLETED", "PENDING", "IDP_CREATED", "EVENT_QUEUED"].includes(payload?.data?.status)) {
    return NextResponse.json({ code: response.status === 409 ? "REGISTRATION_CONFLICT" : "REGISTRATION_FAILED", message: "Chưa thể đăng ký. Hãy kiểm tra thông tin hoặc thử lại với cùng yêu cầu." }, { status: response.status === 409 ? 409 : response.status === 400 || response.status === 422 ? 422 : 503 });
  }
  return NextResponse.json({ status: ["ACTIVE", "COMPLETED"].includes(payload.data.status) ? "REGISTERED" : "PROCESSING" }, { status: 202, headers: { "Cache-Control": "no-store", "Retry-After": "3" } });
}

export async function registerAutoSession(request: NextRequest) {
  if (!hasTrustedOrigin(request)) return NextResponse.json({ code: "ORIGIN_NOT_ALLOWED" }, { status: 403 });
  const body = await request.json().catch(() => null);
  if (!body || typeof body.email !== "string" || !body.email.trim() || typeof body.password !== "string" || !body.password) {
    return NextResponse.json({ code: "AUTO_SESSION_FAILED", message: "Chưa thể tạo phiên đăng nhập tự động." }, { status: 400 });
  }
  try {
    const upstream = await fetch(`${identityBase()}/public/auth/password-session`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify({ email: body.email.trim(), password: body.password, clientType: "web" }),
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(8000)
    });
    const payload = await upstream.json().catch(() => null) as { success?: boolean; data?: { sessionId?: unknown } } | null;
    const sessionId = payload?.data?.sessionId;
    if (!upstream.ok || payload?.success !== true || typeof sessionId !== "string" || !sessionId) {
      return NextResponse.json(
        { code: "AUTO_SESSION_FAILED", message: "Chưa thể tạo phiên đăng nhập tự động. Hãy đăng nhập để kiểm tra hồ sơ." },
        { status: upstream.status === 400 || upstream.status === 401 ? 401 : 503, headers: { "Cache-Control": "no-store" } }
      );
    }
    const response = NextResponse.json({ authenticated: true }, { headers: { "Cache-Control": "no-store" } });
    response.cookies.set("OMAMA_SESSION", sessionId, {
      httpOnly: true,
      sameSite: "lax",
      secure: process.env.NODE_ENV === "production",
      path: "/",
      maxAge: 30 * 24 * 60 * 60
    });
    return response;
  } catch {
    return NextResponse.json({ code: "AUTO_SESSION_FAILED", message: "Chưa thể tạo phiên đăng nhập tự động. Hãy đăng nhập để kiểm tra hồ sơ." }, { status: 503, headers: { "Cache-Control": "no-store" } });
  }
}
