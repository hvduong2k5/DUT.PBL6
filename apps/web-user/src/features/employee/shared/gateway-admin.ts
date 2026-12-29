import { NextRequest, NextResponse } from "next/server";
import { readAccessTokenCookie } from "@/lib/auth/access-token-cookie";
import { usesIdentityBff } from "@/lib/auth/oidc-config";
import { applyTrustedSessionCookie } from "@/lib/auth/server-credential";
import { readBoundedText } from "@/lib/server/read-bounded-text";
import { gatewayUpstreamUrl } from "@/lib/upstream";

const MAX_UPSTREAM_BYTES = 1024 * 1024;

export class GatewayAdminError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string
  ) {
    super(message);
    this.name = "GatewayAdminError";
  }
}

export function gatewayAdminFailure(cause: unknown, unavailableMessage: string) {
  if (cause instanceof GatewayAdminError) {
    return NextResponse.json(
      { code: cause.code, message: cause.message, requestId: crypto.randomUUID() },
      { status: cause.status, headers: { "Cache-Control": "no-store" } }
    );
  }
  return NextResponse.json(
    { code: "UPSTREAM_UNAVAILABLE", message: unavailableMessage, requestId: crypto.randomUUID() },
    { status: 503, headers: { "Cache-Control": "no-store" } }
  );
}

function upstreamError(payload: unknown): { code?: string; message?: string } {
  if (!payload || typeof payload !== "object" || Array.isArray(payload)) return {};
  const source = payload as Record<string, unknown>;
  const nested = source.error;
  if (nested && typeof nested === "object" && !Array.isArray(nested)) {
    const error = nested as Record<string, unknown>;
    return {
      code: typeof error.code === "string" ? error.code : undefined,
      message: typeof error.message === "string" ? error.message : undefined
    };
  }
  return {
    code: typeof source.code === "string" ? source.code : undefined,
    message: typeof source.message === "string"
      ? source.message
      : typeof source.error === "string" ? source.error : undefined
  };
}

/**
 * Staff routes identity can relay in identity-BFF mode, where the credential
 * is an opaque OMAMA_SESSION cookie only identity can translate into a
 * principal. Identity exposes these translating proxies under
 * `{IDENTITY_UPSTREAM_URL}/admin/<service>-api/...`; any other staff route
 * has no relay and keeps answering a clear 503 instead of forwarding the
 * session id as a bearer token.
 */
const IDENTITY_BFF_RELAYS: ReadonlyArray<{ prefix: string; relay: string }> = [
  { prefix: "/admin/coupons", relay: "/admin/promotion-api/coupons" },
  { prefix: "/admin/customers", relay: "/admin/profile-api/customers" }
];

function identityBffRelayPath(path: string): string | undefined {
  for (const { prefix, relay } of IDENTITY_BFF_RELAYS) {
    if (path === prefix || path.startsWith(`${prefix}/`) || path.startsWith(`${prefix}?`)) {
      return `${relay}${path.slice(prefix.length)}`;
    }
  }
  return undefined;
}

/**
 * Calls a staff backend route behind the API gateway (`/api/v1/admin/...`)
 * with the employee access token. In identity-BFF mode the known routes
 * above relay through identity with the session cookie and trusted Origin;
 * unknown routes answer a clear 503.
 */
export async function gatewayAdminFetch(
  request: NextRequest,
  path: string,
  init: { method?: string; body?: unknown } = {}
): Promise<{ status: number; payload: unknown }> {
  const headers = new Headers({ Accept: "application/json" });
  let base: string;
  let upstreamPath = path;
  if (usesIdentityBff()) {
    const relayPath = identityBffRelayPath(path);
    if (!relayPath) {
      throw new GatewayAdminError(503, "STAFF_JWT_REQUIRED", "Chức năng này cần phiên đăng nhập SSO; chế độ identity-BFF chưa có relay cho dịch vụ này.");
    }
    upstreamPath = relayPath;
    base = (process.env.IDENTITY_UPSTREAM_URL ?? "http://127.0.0.1:8016/api/v1").replace(/\/+$/u, "");
    let session: string | undefined;
    try {
      // Sets Cookie: OMAMA_SESSION=... plus the trusted Origin identity
      // requires for session-authenticated calls; never an Authorization
      // header carrying the opaque session id.
      session = applyTrustedSessionCookie(headers, request);
    } catch {
      throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Chưa cấu hình địa chỉ web công khai cho quản trị.");
    }
    if (!session) {
      throw new GatewayAdminError(503, "STAFF_TOKEN_UNAVAILABLE", "Phiên hiện tại không có cookie đăng nhập nhân viên. Vui lòng đăng nhập lại.");
    }
  } else {
    const token = readAccessTokenCookie(request.cookies);
    if (!token) {
      throw new GatewayAdminError(503, "STAFF_TOKEN_UNAVAILABLE", "Phiên hiện tại không có token truy cập nhân viên. Vui lòng đăng nhập lại bằng SSO.");
    }
    headers.set("Authorization", `Bearer ${token}`);
    base = gatewayUpstreamUrl();
  }
  let url: URL;
  try {
    url = new URL(`${base}${upstreamPath}`);
  } catch {
    throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Chưa cấu hình API gateway cho quản trị.");
  }
  if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username || url.password) {
    throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Chưa cấu hình API gateway cho quản trị.");
  }
  let body: string | undefined;
  if (init.body !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(init.body);
  }

  const method = init.method ?? "GET";
  let upstream: Response | undefined;
  // A redeployed upstream can leave the gateway/web tier holding a stale
  // address for a few seconds; one retry on a read absorbs that window
  // instead of surfacing a bare 503. Mutations are never replayed.
  for (let attempt = 0; attempt < 2 && !upstream; attempt += 1) {
    try {
      upstream = await fetch(url, {
        method,
        headers,
        body,
        cache: "no-store",
        redirect: "manual",
        signal: AbortSignal.timeout(9000)
      });
    } catch (cause) {
      const code = cause instanceof Error && "cause" in cause
        ? (cause.cause as { code?: unknown } | undefined)?.code : undefined;
      console.error("gatewayAdminFetch upstream fetch failed", {
        path: upstreamPath, method, attempt,
        name: cause instanceof Error ? cause.name : typeof cause,
        code: typeof code === "string" ? code : undefined
      });
      if (method !== "GET" || attempt === 1) {
        throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Dịch vụ quản trị đang gián đoạn; vui lòng thử lại sau.");
      }
      await new Promise((resolve) => setTimeout(resolve, 400));
    }
  }
  if (!upstream) {
    throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Dịch vụ quản trị đang gián đoạn; vui lòng thử lại sau.");
  }
  if (upstream.status >= 300 && upstream.status < 400) {
    await upstream.body?.cancel();
    throw new GatewayAdminError(503, "UPSTREAM_UNAVAILABLE", "Dịch vụ quản trị phản hồi chuyển hướng không hợp lệ.");
  }
  if (!(upstream.headers.get("content-type") ?? "").includes("application/json")) {
    await upstream.body?.cancel();
    throw new GatewayAdminError(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ quản trị chưa hợp lệ.");
  }
  let payload: unknown;
  try {
    payload = JSON.parse(await readBoundedText(upstream.body, MAX_UPSTREAM_BYTES));
  } catch {
    throw new GatewayAdminError(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ quản trị chưa hợp lệ.");
  }
  if (!upstream.ok) {
    const error = upstreamError(payload);
    const status = upstream.status >= 400 && upstream.status <= 599 ? upstream.status : 502;
    throw new GatewayAdminError(
      status >= 500 && status !== 503 ? 503 : status,
      error.code ?? "UPSTREAM_ERROR",
      error.message ?? "Dịch vụ quản trị từ chối yêu cầu."
    );
  }
  return { status: upstream.status, payload };
}

export function jsonNoStore(payload: unknown, status = 200) {
  return NextResponse.json(payload, { status, headers: { "Cache-Control": "no-store" } });
}
