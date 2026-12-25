import type { NextRequest } from "next/server";
import { applyTrustedAuthorization } from "@/lib/auth/server-credential";
import { traceabilityPublicUpstreamUrl } from "@/lib/upstream";

const SCENARIO_PATTERN = /^[a-z0-9-]+$/u;

async function fetchTrace(url: string, headers: Headers): Promise<Response | null> {
  try {
    return await fetch(url, {
      headers,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(5000)
    });
  } catch {
    return null;
  }
}

async function passThrough(upstream: Response): Promise<Response> {
  return new Response(await upstream.arrayBuffer(), {
    status: upstream.status,
    headers: {
      "Content-Type": upstream.headers.get("content-type") ?? "application/json",
      "Cache-Control": "no-store"
    }
  });
}

/**
 * Public trace lookup. The contract route is the gateway's
 * GET /api/v2/trace/{qr_code} (Kong rewrites it to traceability-service
 * /api/v1/trace/{qr_code}); the customer-core mount never owned trace.
 * A definitive gateway answer (200, 410, other 4xx) is returned as-is.
 * Only an unknown code (404), a gateway/service failure (5xx) or a
 * network error falls back to the legacy /trace/{code} mount, and only
 * where that mount can actually serve it: a root-shaped
 * CUSTOMER_CORE_UPSTREAM_URL (the local mock). The identity
 * customer-api mount allowlists its paths and never serves /trace, so
 * falling back there only spends another gateway request (against the
 * shared rate-limit budget), adds up to a second upstream timeout and
 * masks the primary status/body with its empty 404. An explicit
 * TRACEABILITY_UPSTREAM_URL (direct service, as the traceability CI
 * fixture sets) is likewise authoritative: no fallback at all.
 */
export async function publicTraceProxy(request: NextRequest, qrCode: string): Promise<Response> {
  const code = encodeURIComponent(qrCode);
  const primary = await fetchTrace(
    `${traceabilityPublicUpstreamUrl()}/${code}`,
    new Headers({ Accept: "application/json" })
  );
  if (primary && primary.status !== 404 && primary.status < 500) return passThrough(primary);

  const legacyBase = (process.env.CUSTOMER_CORE_UPSTREAM_URL ?? "http://127.0.0.1:4010/api/v1").replace(/\/$/u, "");
  const explicitUpstream = Boolean(process.env.TRACEABILITY_UPSTREAM_URL?.trim());
  if (explicitUpstream || legacyBase.endsWith("/customer-api")) {
    if (primary) return passThrough(primary);
    return Response.json(
      { error_code: "ERR_UPSTREAM_UNAVAILABLE", user_message: "Dịch vụ truy xuất tạm thời gián đoạn." },
      { status: 503 }
    );
  }
  const headers = new Headers({ Accept: "application/json" });
  applyTrustedAuthorization(headers, request);
  const scenario = request.nextUrl.searchParams.get("mockScenario");
  if (process.env.NODE_ENV !== "production" && scenario && SCENARIO_PATTERN.test(scenario)) {
    headers.set("X-Mock-Scenario", scenario);
  }
  const fallback = await fetchTrace(`${legacyBase}/trace/${code}`, headers);
  if (fallback && (fallback.ok || fallback.status === 404 || fallback.status === 410)) {
    return passThrough(fallback);
  }
  if (primary) return passThrough(primary);
  return Response.json(
    { error_code: "ERR_UPSTREAM_UNAVAILABLE", user_message: "Dịch vụ truy xuất tạm thời gián đoạn." },
    { status: 503 }
  );
}
