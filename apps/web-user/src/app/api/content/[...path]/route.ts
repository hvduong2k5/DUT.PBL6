import { NextRequest } from "next/server";
import { gatewayUpstreamUrl } from "@/lib/upstream";

export const dynamic = "force-dynamic";

const ALLOWED = new Set(["articles"]);
const FORWARDED = ["cache-control", "etag", "x-request-id", "last-modified"];

function error(status: number, code: string, message: string) {
  return Response.json({ code, message, requestId: "BFF-CONTENT" }, { status });
}

function copyHeaders(upstream: Response) {
  const headers = new Headers();
  const contentType = upstream.headers.get("content-type");
  if (contentType) headers.set("Content-Type", contentType);
  for (const name of FORWARDED) {
    const value = upstream.headers.get(name);
    if (value) headers.set(name, value);
  }
  return headers;
}

async function relayError(upstream: Response): Promise<Response> {
  const contentType = upstream.headers.get("content-type") ?? "";
  let payload: unknown;
  if (contentType.includes("application/json")) {
    try { payload = await upstream.json(); } catch { payload = undefined; }
  }
  const body = payload && typeof payload === "object" && !Array.isArray(payload)
    ? payload
    : { code: "CONTENT_UPSTREAM_ERROR", message: "Không thể tải nội dung lúc này.", requestId: upstream.headers.get("x-request-id") ?? "BFF-CONTENT" };
  return Response.json(body, { status: upstream.status, headers: copyHeaders(upstream) });
}

export async function GET(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const parts = (await context.params).path ?? [];
  if (parts.length < 1 || parts.length > 2 || !ALLOWED.has(parts[0])) {
    return error(404, "NOT_FOUND", "Content route is not available.");
  }
  const upstreamPath = parts.map((p) => encodeURIComponent(p)).join("/");
  const qs = request.nextUrl.searchParams.toString();
  const url = `${gatewayUpstreamUrl()}/${upstreamPath}${qs ? `?${qs}` : ""}`;
  try {
    const upstream = await fetch(url, {
      method: "GET",
      headers: { Accept: "application/json" },
      cache: "no-store",
      redirect: "manual",
    });
    if (!upstream.ok) return relayError(upstream);
    const contentType = upstream.headers.get("content-type") ?? "";
    if (!contentType.includes("application/json")) {
      return error(502, "INVALID_CONTENT_RESPONSE", "Dữ liệu nội dung không đúng định dạng.");
    }
    const payload = await upstream.json();
    return Response.json(payload, { status: upstream.status, headers: copyHeaders(upstream) });
  } catch {
    return error(503, "CONTENT_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ nội dung.");
  }
}
