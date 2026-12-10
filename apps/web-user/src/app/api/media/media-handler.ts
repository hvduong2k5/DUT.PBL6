import { request as httpRequest } from "node:http";
import { request as httpsRequest } from "node:https";
import { Readable, Transform } from "node:stream";
import { pipeline } from "node:stream/promises";
import { NextRequest, NextResponse } from "next/server";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { getTrustedAccessToken } from "@/lib/auth/server-credential";
import { usesIdentityBff } from "@/lib/auth/oidc-config";
import type { MediaPurpose } from "@/lib/media/types";

const MAX_MEDIA_BYTES = 104_857_600;
const MEDIA_PURPOSES = new Set<string>([
  "CATALOG_PRODUCT",
  "CATALOG_CATEGORY",
  "OCOP_CERTIFICATE",
  "SHIPPING_VIDEO",
  "B2B_DOCUMENT",
  "REFUND_EVIDENCE",
  "AVATAR",
]);

export function isMediaPurpose(value: string | undefined): value is MediaPurpose {
  return value !== undefined && MEDIA_PURPOSES.has(value);
}

function failure(code: string, message: string, status: number) {
  return NextResponse.json(
    { code, message, requestId: `BFF-MEDIA-${code}` },
    { status, headers: { "Cache-Control": "no-store" } },
  );
}

/**
 * Only presigned URLs issued by media-service, on an explicitly configured
 * storage origin, may receive bytes. Neither a URL nor an object key is
 * accepted from the browser. Server relay also avoids browser CORS and
 * private Docker DNS names (mirrors the packing video relay).
 */
export function mediaStorageUploadTarget(raw: string) {
  const url = new URL(raw);
  const allowed = new URL(process.env.MEDIA_STORAGE_UPLOAD_ORIGIN ?? "");
  if (url.origin !== allowed.origin || !["http:", "https:"].includes(url.protocol) || url.username || url.password || url.hash) {
    throw new Error("Untrusted upload origin");
  }
  const connect = process.env.MEDIA_STORAGE_UPLOAD_CONNECT_ORIGIN;
  const target = connect ? new URL(connect) : url;
  if (!["http:", "https:"].includes(target.protocol) || target.username || target.password || (connect && (target.pathname !== "/" || target.search || target.hash))) {
    throw new Error("Invalid storage connection origin");
  }
  return { url, target };
}

function mediaUpstreamBase() {
  return (process.env.MEDIA_SERVICE_UPSTREAM_URL ?? "http://127.0.0.1:8007").replace(/\/$/u, "");
}

function resolveBearer(request: NextRequest): string | NextResponse {
  // In Identity-BFF mode the trusted cookie is an opaque session id that
  // media-service cannot verify; never fabricate an identity for it.
  if (usesIdentityBff()) {
    return failure(
      "MEDIA_AUTH_UNAVAILABLE",
      "Media upload đang không khả dụng trong chế độ đăng nhập hiện tại. Hãy thử lại sau khi hệ thống xác thực được cập nhật.",
      503,
    );
  }
  const token = getTrustedAccessToken(request);
  if (!token) return failure("UNAUTHENTICATED", "Hãy đăng nhập để tải tệp lên.", 401);
  return token;
}

async function streamToStorage(request: NextRequest, uploadUrl: string, mediaType: string, size: number) {
  const { url, target } = mediaStorageUploadTarget(uploadUrl);
  let received = 0;
  const bounded = new Transform({
    transform(chunk: Buffer, _encoding, callback) {
      received += chunk.length;
      callback(received > size ? new Error("Media exceeds declared size") : null, received > size ? undefined : chunk);
    },
    flush(callback) {
      callback(received === size ? undefined : new Error("Media length mismatch"));
    },
  });
  const upload = (target.protocol === "https:" ? httpsRequest : httpRequest)({
    hostname: target.hostname,
    port: target.port,
    path: url.pathname + url.search,
    method: "PUT",
    headers: { Host: url.host, "Content-Type": mediaType, "Content-Length": size },
  });
  upload.setTimeout(120_000, () => upload.destroy(new Error("Upload timeout")));
  const abort = () => upload.destroy(new Error("Upload cancelled"));
  request.signal.addEventListener("abort", abort, { once: true });
  const result = new Promise<void>((resolve, reject) => {
    upload.on("error", reject);
    upload.on("response", (response) => {
      response.resume();
      response.on("end", () => (response.statusCode && response.statusCode >= 200 && response.statusCode < 300 ? resolve() : reject(new Error("Storage rejected upload"))));
      response.on("error", reject);
    });
  });
  try {
    await Promise.all([pipeline(Readable.fromWeb(request.body as never), bounded, upload), result]);
  } finally {
    request.signal.removeEventListener("abort", abort);
  }
}

async function handleUpload(request: NextRequest) {
  if (!hasTrustedOrigin(request)) return failure("UNTRUSTED_ORIGIN", "Origin không hợp lệ.", 403);
  const token = resolveBearer(request);
  if (token instanceof NextResponse) return token;

  const purpose = request.headers.get("x-media-purpose") ?? "";
  const size = Number(request.headers.get("x-media-size"));
  const mediaType = request.headers.get("content-type") ?? "";
  const sha256 = request.headers.get("x-media-sha256") ?? "";
  const idempotencyKey = request.headers.get("idempotency-key") ?? "";
  const encodedName = request.headers.get("x-media-file-name") ?? "";
  let fileName = "";
  try {
    fileName = decodeURIComponent(encodedName);
  } catch {
    fileName = encodedName;
  }
  if (
    !isMediaPurpose(purpose) ||
    !Number.isSafeInteger(size) ||
    size <= 0 ||
    size > MAX_MEDIA_BYTES ||
    !mediaType ||
    !/^[0-9a-f]{64}$/u.test(sha256) ||
    idempotencyKey.length < 8 ||
    idempotencyKey.length > 128 ||
    !fileName ||
    fileName.length > 500 ||
    !request.body
  ) {
    return failure("INVALID_MEDIA", "Thông tin tệp tải lên không hợp lệ.", 400);
  }

  const base = mediaUpstreamBase();
  let sessionResponse: Response;
  try {
    sessionResponse = await fetch(`${base}/api/v1/media/upload-sessions`, {
      method: "POST",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
        "Idempotency-Key": idempotencyKey,
      },
      body: JSON.stringify({ purpose, fileName, mediaType, sizeBytes: size, sha256 }),
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return failure("MEDIA_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ Media.", 503);
  }
  if (!sessionResponse.ok) {
    return new NextResponse(sessionResponse.body, {
      status: sessionResponse.status,
      headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
    });
  }
  const session = (await sessionResponse.json()) as { uploadSessionId: string; uploadUrl: string; fileId: string };

  try {
    await streamToStorage(request, session.uploadUrl, mediaType, size);
  } catch {
    return failure("MEDIA_UPLOAD_FAILED", "Tải nội dung tệp lên kho lưu trữ thất bại.", 502);
  }

  let completeResponse: Response;
  try {
    completeResponse = await fetch(`${base}/api/v1/media/upload-sessions/${encodeURIComponent(session.uploadSessionId)}/complete`, {
      method: "POST",
      headers: { Accept: "application/json", Authorization: `Bearer ${token}` },
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return failure("MEDIA_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ Media.", 503);
  }
  return new NextResponse(completeResponse.body, {
    status: completeResponse.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

async function handleViewUrl(request: NextRequest, fileId: string) {
  const token = resolveBearer(request);
  if (token instanceof NextResponse) return token;
  const expiry = request.nextUrl.searchParams.get("expirySeconds") ?? "";
  const suffix = /^\d+$/.test(expiry) ? `?expirySeconds=${expiry}` : "";
  let upstream: Response;
  try {
    upstream = await fetch(`${mediaUpstreamBase()}/api/v1/media/${encodeURIComponent(fileId)}/view-url${suffix}`, {
      headers: { Accept: "application/json", Authorization: `Bearer ${token}` },
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(15_000),
    });
  } catch {
    return failure("MEDIA_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ Media.", 503);
  }
  return new NextResponse(upstream.body, {
    status: upstream.status,
    headers: { "Content-Type": "application/json", "Cache-Control": "no-store" },
  });
}

export async function handleMediaRequest(request: NextRequest, segments: string[]) {
  if (request.method === "POST" && segments.length === 1 && segments[0] === "uploads") {
    return handleUpload(request);
  }
  if (request.method === "GET" && segments.length === 2 && segments[1] === "view-url") {
    return handleViewUrl(request, segments[0]);
  }
  return failure("NOT_FOUND", "Media route không tồn tại.", 404);
}
