import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { readAccessTokenCookie } from "@/lib/auth/access-token-cookie";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { getTrustedAccessToken } from "@/lib/auth/server-credential";
import { ADMIN_MEDIA_MAX_BYTES, ADMIN_MEDIA_PURPOSES, type AdminMediaFile } from "../types";

const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/iu;
/** MIME allowlist mirrored from media-service ALLOWED_MIME_TYPES_BY_PURPOSE. */
const MIME_BY_PURPOSE: Record<string, ReadonlySet<string>> = {
  CATALOG_PRODUCT: new Set(["image/jpeg", "image/png", "image/webp"]),
  CATALOG_CATEGORY: new Set(["image/jpeg", "image/png", "image/webp"]),
  OCOP_CERTIFICATE: new Set(["application/pdf", "image/jpeg", "image/png", "image/webp"]),
  CONTENT_ARTICLE: new Set(["image/jpeg", "image/png", "image/webp"])
};
const FILE_STATUSES = new Set(["AWAITING_UPLOAD", "PROCESSING", "READY", "PROCESSING_FAILED", "ARCHIVED"]);

function fail(code: string, message: string, status: number) {
  return NextResponse.json(
    { code, message, requestId: `BFF-ADMIN-MEDIA-${code}` },
    { status, headers: { "Cache-Control": "no-store" } }
  );
}

function mediaUpstreamBase() {
  // Same upstream the customer media relay uses; Kong routes
  // /api/v1/media/* to media-service when this points at the gateway.
  return (process.env.MEDIA_SERVICE_UPSTREAM_URL ?? "http://127.0.0.1:8007").replace(/\/$/u, "");
}

/**
 * media-service verifies the Keycloak Bearer itself and authorizes per
 * file (owner, or CATALOG_MANAGE with GLOBAL scope for catalog/certificate
 * purposes). Forward only a server-side trusted credential, never a
 * client-supplied header: the OIDC access-token cookie when present, the
 * trusted access token in OIDC mode, or a server-pinned bearer for
 * Identity-BFF deployments whose opaque session media-service cannot
 * verify (mirrors the traceability media relay).
 */
function mediaBearer(request: NextRequest): string | undefined {
  const fromCookie = readAccessTokenCookie(request.cookies)?.trim();
  if (fromCookie) return fromCookie;
  const trusted = getTrustedAccessToken(request);
  if (trusted && !UUID.test(trusted)) return trusted;
  return process.env.MEDIA_SERVICE_BEARER?.trim() || undefined;
}

class UpstreamError extends Error {
  constructor(readonly status: number, readonly code: string, message: string) {
    super(message);
  }
}

async function upstream(
  request: NextRequest,
  path: string,
  init: { method?: string; body?: BodyInit; timeoutMs?: number } = {}
): Promise<Record<string, unknown>> {
  const bearer = mediaBearer(request);
  if (!bearer) {
    throw new UpstreamError(
      503,
      "MEDIA_AUTH_UNAVAILABLE",
      "Media đang không khả dụng trong chế độ đăng nhập hiện tại. Hãy thử lại sau khi hệ thống xác thực được cập nhật."
    );
  }
  let response: Response;
  try {
    response = await fetch(`${mediaUpstreamBase()}/api/v1/media/${path}`, {
      method: init.method ?? "GET",
      headers: { Accept: "application/json", Authorization: `Bearer ${bearer}` },
      body: init.body,
      cache: "no-store",
      redirect: "manual",
      signal: AbortSignal.timeout(init.timeoutMs ?? 15_000)
    });
  } catch {
    throw new UpstreamError(503, "MEDIA_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ Media.");
  }
  const payload: unknown = await response.json().catch(() => ({}));
  const record = payload && typeof payload === "object" && !Array.isArray(payload)
    ? payload as Record<string, unknown>
    : {};
  if (!response.ok) {
    // Nest error bodies carry `message`; never forward upstream internals
    // beyond a safe, known status.
    const message = typeof record.message === "string" && record.message.length <= 300
      ? record.message
      : "Dịch vụ Media từ chối yêu cầu.";
    throw new UpstreamError(
      response.status >= 400 && response.status <= 599 ? response.status : 502,
      typeof record.code === "string" ? record.code : "MEDIA_UPSTREAM_ERROR",
      message
    );
  }
  return record;
}

/**
 * Whitelist projection: bucket and the presigned view/download URLs never
 * reach the browser. objectKey is included because this BFF is gated on
 * CATALOG_MANAGE and catalog product/category image attach needs it.
 */
export function shapeMediaFile(record: Record<string, unknown>): AdminMediaFile {
  const fileId = typeof record.fileId === "string" ? record.fileId : "";
  if (!UUID.test(fileId) || !FILE_STATUSES.has(String(record.status))) {
    throw new UpstreamError(502, "MEDIA_RESPONSE_INVALID", "Dữ liệu tệp Media không đúng contract.");
  }
  return {
    fileId,
    fileName: typeof record.fileName === "string" ? record.fileName : "",
    mediaType: typeof record.mediaType === "string" ? record.mediaType : "",
    sizeBytes: typeof record.sizeBytes === "number" && Number.isFinite(record.sizeBytes) ? record.sizeBytes : 0,
    purpose: typeof record.purpose === "string" ? record.purpose : "",
    accessLevel: typeof record.accessLevel === "string" ? record.accessLevel : "",
    status: String(record.status),
    sha256Checksum: typeof record.sha256Checksum === "string" ? record.sha256Checksum : null,
    objectKey: typeof record.objectKey === "string" ? record.objectKey : undefined,
    createdAt: typeof record.createdAt === "string" ? record.createdAt : "",
    updatedAt: typeof record.updatedAt === "string" ? record.updatedAt : ""
  };
}

async function directUpload(request: NextRequest) {
  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return fail("INVALID_MEDIA", "Dữ liệu tải lên không hợp lệ.", 400);
  }
  const purpose = form.get("purpose");
  const file = form.get("file");
  if (
    typeof purpose !== "string" ||
    !(ADMIN_MEDIA_PURPOSES as readonly string[]).includes(purpose) ||
    !(file instanceof File) ||
    file.size <= 0 ||
    !file.name ||
    file.name.length > 500
  ) {
    return fail("INVALID_MEDIA", "Chọn mục đích và tệp hợp lệ để tải lên.", 400);
  }
  if (file.size > ADMIN_MEDIA_MAX_BYTES) {
    return fail("MEDIA_TOO_LARGE", `Tệp vượt quá giới hạn ${ADMIN_MEDIA_MAX_BYTES / 1024 / 1024} MiB của tải lên trực tiếp.`, 413);
  }
  if (!MIME_BY_PURPOSE[purpose].has(file.type.toLowerCase())) {
    return fail("UNSUPPORTED_MEDIA_TYPE", `Định dạng ${file.type || "không xác định"} không được hỗ trợ cho mục đích ${purpose}.`, 415);
  }
  const relay = new FormData();
  relay.set("purpose", purpose);
  relay.set("file", file, file.name);
  const result = await upstream(request, "direct-upload", { method: "POST", body: relay, timeoutMs: 60_000 });
  return NextResponse.json(shapeMediaFile(result), { status: 201, headers: { "Cache-Control": "no-store" } });
}

async function downloadUrl(request: NextRequest, fileId: string) {
  const expiry = request.nextUrl.searchParams.get("expirySeconds") ?? "";
  const suffix = /^\d{1,4}$/u.test(expiry) ? `?expirySeconds=${expiry}` : "";
  const result = await upstream(request, `${encodeURIComponent(fileId)}/download-url${suffix}`);
  const url = typeof result.url === "string" ? result.url : "";
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    throw new UpstreamError(502, "MEDIA_RESPONSE_INVALID", "Liên kết tải xuống không hợp lệ.");
  }
  if (!["http:", "https:"].includes(parsed.protocol) || parsed.username || parsed.password) {
    throw new UpstreamError(502, "MEDIA_RESPONSE_INVALID", "Liên kết tải xuống không hợp lệ.");
  }
  return NextResponse.json(
    {
      fileId,
      url: parsed.href,
      disposition: typeof result.disposition === "string" ? result.disposition : "attachment",
      expiresAt: typeof result.expiresAt === "string" ? result.expiresAt : ""
    },
    { headers: { "Cache-Control": "no-store" } }
  );
}

/**
 * Allowlisted admin media BFF:
 * - POST   /api/admin/media/direct-upload
 * - GET    /api/admin/media/files/{fileId}
 * - GET    /api/admin/media/files/{fileId}/download-url
 * - DELETE /api/admin/media/files/{fileId}
 * Gated on CATALOG_MANAGE, the same grant media-service requires to upload
 * and to manage other owners' catalog/certificate files.
 */
export async function handleAdminMedia(request: NextRequest, segments: string[]) {
  const upload = request.method === "POST" && segments.length === 1 && segments[0] === "direct-upload";
  const fileRead = request.method === "GET" && segments.length === 2 && segments[0] === "files" && UUID.test(segments[1]);
  const fileDownload = request.method === "GET" && segments.length === 3 && segments[0] === "files" && UUID.test(segments[1]) && segments[2] === "download-url";
  const fileDelete = request.method === "DELETE" && segments.length === 2 && segments[0] === "files" && UUID.test(segments[1]);
  if (!upload && !fileRead && !fileDownload && !fileDelete) {
    return fail("NOT_FOUND", "Đường dẫn thư viện ảnh & tệp không tồn tại.", 404);
  }
  try {
    const session = await requireEmployeeSession(request);
    const canCatalog = session.permissions.includes("CATALOG_MANAGE");
    const canContent = session.permissions.some((p) => p.startsWith("CONTENT_ARTICLE_"));
    if (!canCatalog && !canContent) {
      return fail("PERMISSION_FORBIDDEN", "Cần quyền quản lý danh mục hoặc quản lý nội dung để dùng thư viện ảnh & tệp.", 403);
    }
    if (request.method !== "GET" && !hasTrustedOrigin(request)) {
      return fail("UNTRUSTED_ORIGIN", "Origin không hợp lệ.", 403);
    }
    if (upload) return await directUpload(request);
    if (fileDownload) return await downloadUrl(request, segments[1]);
    const result = await upstream(request, encodeURIComponent(segments[1]), {
      method: fileDelete ? "DELETE" : "GET"
    });
    return NextResponse.json(shapeMediaFile(result), { headers: { "Cache-Control": "no-store" } });
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return fail(cause.code, cause.message, cause.status);
    if (cause instanceof UpstreamError) return fail(cause.code, cause.message, cause.status);
    return fail("MEDIA_UPSTREAM_UNAVAILABLE", "Không thể xử lý yêu cầu tệp media lúc này.", 503);
  }
}
