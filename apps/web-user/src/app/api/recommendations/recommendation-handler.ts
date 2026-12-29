import { randomBytes, timingSafeEqual } from "node:crypto";
import { NextRequest, NextResponse } from "next/server";
import { resolveCustomerCredential } from "@/lib/auth/customer-auth";
import { credentialHeaders } from "@/lib/auth/server-credential";
import { publicWebOrigin } from "@/lib/auth/oidc-config";
import { aiAgentUpstreamUrl, gatewayUpstreamUrl } from "@/lib/upstream";
import type { Placement, Recommendations } from "@/lib/recommendation/types";

const CSRF = "oma_rec_csrf";

function error(status: number, code: string) {
  return NextResponse.json({ code, message: "Chưa thể tải gợi ý sản phẩm.", requestId: crypto.randomUUID() },
    { status, headers: { "Cache-Control": "private, no-store" } });
}

function origin(request: NextRequest) {
  if (process.env.WEB_PUBLIC_URL || process.env.NODE_ENV === "production") return publicWebOrigin();
  if (!["localhost", "127.0.0.1", "[::1]"].includes(request.nextUrl.hostname)) throw new Error("Web origin required");
  return request.nextUrl.origin;
}

async function limitedBody(request: NextRequest) {
  if (request.headers.get("content-type")?.split(";")[0] !== "application/json") throw new Error("JSON required");
  const reader = request.body?.getReader();
  if (!reader) throw new Error("Body required");
  const chunks: Uint8Array[] = [];
  let length = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      length += value.byteLength;
      if (length > 4096) { await reader.cancel(); throw new Error("Body exceeds limit"); }
      chunks.push(value);
    }
  } finally { reader.releaseLock(); }
  return Buffer.concat(chunks);
}


const PLACEMENTS: Placement[] = ["home", "product_detail", "cart"];

/**
 * The gateway only routes GET /api/v1/ai/recommendations (ai-agent-service);
 * the Analytics paths (/api/v1/products/recommended, /api/v1/recommendations/*)
 * have no Kong route. The list therefore goes to the AI endpoint, whose
 * query names (product_id, sku_codes) and item shape ({id, sku, price_vnd})
 * are translated here so the rail keeps its existing contract. Consent and
 * behaviour events stay on the Analytics upstream: ai-agent's /ai/consent is
 * chat-history consent, a different domain with no versioned opt-in.
 */
function aiRecommendationsUrl(request: NextRequest): URL | null {
  const query = request.nextUrl.searchParams;
  const placement = query.get("placement") ?? "home";
  if (!PLACEMENTS.includes(placement as Placement)) return null;
  const url = new URL(`${aiAgentUpstreamUrl()}/api/v1/ai/recommendations`);
  url.searchParams.set("placement", placement);
  const productId = query.get("productId");
  if (placement === "product_detail" && productId) url.searchParams.set("product_id", productId);
  if (placement === "cart") {
    const codes = query.getAll("skuCodes").flatMap((value) => value.split(",")).map((v) => v.trim()).filter(Boolean);
    if (codes.length) url.searchParams.set("sku_codes", codes.join(","));
  }
  return url;
}

function mapAiRecommendations(payload: unknown, placement: Placement): Recommendations | null {
  if (!payload || typeof payload !== "object" || !Array.isArray((payload as { items?: unknown }).items)) return null;
  const items = ((payload as { items: unknown[] }).items)
    .filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === "object")
    .filter((item) => typeof item.id === "string" && item.id
      && typeof item.sku === "string" && item.sku
      && typeof item.name === "string" && item.name
      && Number.isSafeInteger(item.price_vnd) && (item.price_vnd as number) >= 1)
    .map((item, index) => ({
      productId: item.id as string,
      skuCode: item.sku as string,
      slug: typeof item.slug === "string" && item.slug ? item.slug : (item.id as string),
      name: item.name as string,
      thumbnailUrl: typeof item.thumbnail_url === "string" ? item.thumbnail_url : "",
      priceVnd: item.price_vnd as number,
      rank: index + 1,
      algorithmVersion: "ai-agent",
      reasonCode: ""
    }));
  return {
    recommendationId: crypto.randomUUID(),
    placement,
    strategy: items.length ? "FALLBACK" : "EMPTY",
    reasonCodes: [],
    items
  };
}

function catalogImage(payload: unknown): string {
  if (!payload || typeof payload !== "object") return "";
  const item = payload as Record<string, unknown>;
  const data = item.data && typeof item.data === "object"
    ? item.data as Record<string, unknown> : item;
  for (const key of ["thumbnail_url", "thumbnailUrl", "cover_image_url", "coverImageUrl"]) {
    const value = data[key];
    if (typeof value === "string" && value && !value.includes("cdn.omama.vn")) return value;
  }
  const images = data.images ?? data.image_urls ?? data.imageUrls;
  if (Array.isArray(images)) {
    for (const image of images) {
      if (typeof image === "string" && image && !image.includes("cdn.omama.vn")) return image;
      if (image && typeof image === "object") {
        const url = (image as Record<string, unknown>).url;
        if (typeof url === "string" && url && !url.includes("cdn.omama.vn")) return url;
      }
    }
  }
  return "";
}

/**
 * Older ai-agent deployments answer recommendations without slug or
 * thumbnail_url, which left the home rail showing a text placeholder even
 * though Catalog has the cover image. Backfill both from the public
 * Catalog detail; a failed lookup keeps the original item untouched.
 */
async function enrichFromCatalog(mapped: Recommendations): Promise<Recommendations> {
  const missing = mapped.items.filter((item) => !item.thumbnailUrl || item.slug === item.productId);
  if (!missing.length) return mapped;
  await Promise.all(missing.map(async (item) => {
    try {
      const response = await fetch(
        `${gatewayUpstreamUrl()}/products/${encodeURIComponent(item.productId)}`,
        { headers: { Accept: "application/json" }, cache: "no-store", redirect: "manual",
          signal: AbortSignal.timeout(2000) });
      if (!response.ok) return;
      const payload: unknown = await response.json().catch(() => null);
      const image = catalogImage(payload);
      if (image && !item.thumbnailUrl) item.thumbnailUrl = image;
      const data = payload && typeof payload === "object"
        ? ((payload as Record<string, unknown>).data ?? payload) as Record<string, unknown>
        : null;
      if (data && typeof data.slug === "string" && data.slug) item.slug = data.slug;
    } catch { /* keep the recommendation as-is */ }
  }));
  return mapped;
}

export async function recommendationProxy(request: NextRequest, path: string[]) {
  const route = path.join("/");
  const allowed = route === "" && request.method === "GET"
    || route === "consent" && ["GET", "PUT"].includes(request.method)
    || route === "events" && request.method === "POST";
  if (!allowed) return error(404, "NOT_FOUND");
  if (process.env.NEXT_PUBLIC_RECOMMENDATIONS_ENABLED !== "true") return error(503, "RECOMMENDATION_DISABLED");
  const base = process.env.ANALYTICS_RECOMMENDATION_UPSTREAM_URL;
  if (route && !base) return error(503, "RECOMMENDATION_UPSTREAM_MISSING");
  const headers = new Headers({ Accept: "application/json" });
  let body: Buffer | undefined;
  try {
    const webOrigin = origin(request);
    const auth = await resolveCustomerCredential(request);
    credentialHeaders(headers, auth.credential);
    if (request.method !== "GET") {
      const cookie = request.cookies.get(CSRF)?.value ?? "";
      const token = request.headers.get("x-csrf-token") ?? "";
      if (request.headers.get("origin") !== webOrigin || !/^[A-Za-z0-9_-]{43}$/u.test(cookie)
        || token.length !== cookie.length || !timingSafeEqual(Buffer.from(cookie), Buffer.from(token))) {
        return error(403, "INVALID_CSRF_TOKEN");
      }
      try { body = await limitedBody(request); } catch { return error(400, "INVALID_RECOMMENDATION_BODY"); }
      headers.set("Content-Type", "application/json");
      headers.set("Origin", webOrigin);
      for (const name of ["if-match", "idempotency-key"]) {
        const value = request.headers.get(name);
        if (value) headers.set(name, value);
      }
    }
    let url: URL;
    if (!route) {
      const aiUrl = aiRecommendationsUrl(request);
      if (!aiUrl) return error(400, "INVALID_RECOMMENDATION_QUERY");
      url = aiUrl;
    } else {
      url = new URL(base!.replace(/\/$/u, "") + `/api/v1/recommendations/${route}`);
    }
    const upstream = await fetch(url, { method: request.method, headers,
      body: body ? new Uint8Array(body) : undefined, cache: "no-store", redirect: "manual",
      // The AI endpoint resolves Analytics + Catalog + stock before answering.
      signal: AbortSignal.timeout(route ? 1000 : 10000) });
    if (upstream.status >= 300 && upstream.status < 400) return auth.finalize(error(502, "INVALID_RECOMMENDATION_REDIRECT"));
    if (!route && upstream.ok) {
      const placement = (url.searchParams.get("placement") ?? "home") as Placement;
      const mapped = mapAiRecommendations(await upstream.json().catch(() => null), placement);
      if (!mapped) return auth.finalize(error(502, "INVALID_RECOMMENDATION_RESPONSE"));
      return auth.finalize(NextResponse.json(await enrichFromCatalog(mapped),
        { headers: { "Cache-Control": "private, no-store" } }));
    }
    const responseHeaders = new Headers({ "Cache-Control": "private, no-store" });
    for (const name of ["content-type", "etag", "retry-after", "x-request-id"]) {
      const value = upstream.headers.get(name);
      if (value) responseHeaders.set(name, value);
    }
    const response = new NextResponse(await upstream.arrayBuffer(), { status: upstream.status, headers: responseHeaders });
    if (route === "consent" && request.method === "GET" && upstream.ok && !request.cookies.has(CSRF)) {
      response.cookies.set(CSRF, randomBytes(32).toString("base64url"), {
        path: "/", sameSite: "strict", secure: webOrigin.startsWith("https:"), maxAge: 86400, httpOnly: false
      });
    }
    return auth.finalize(response);
  } catch (cause) {
    if (cause && typeof cause === "object" && "status" in cause && "code" in cause) {
      const status = Number((cause as { status: unknown }).status) || 503;
      const code = String((cause as { code: unknown }).code);
      return NextResponse.json({ code, message: status === 401 ? "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại." : "Chưa thể tải gợi ý sản phẩm.", requestId: crypto.randomUUID() }, { status, headers: { "Cache-Control": "private, no-store" } });
    }
    return error(503, "RECOMMENDATION_TEMPORARILY_UNAVAILABLE");
  }
}
