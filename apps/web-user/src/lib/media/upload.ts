import { MediaPurpose, MediaUploadError, UploadedMedia } from "./types";

export interface UploadMediaOptions {
  /** Stable retry key; a fresh UUID is generated when omitted. */
  idempotencyKey?: string;
  /** Override the stored file name (defaults to `File.name`). */
  fileName?: string;
  /** Precomputed lowercase hex SHA-256 of the file bytes. */
  sha256?: string;
  /** 0..1 progress of the browser -> BFF relay leg. */
  onProgress?: (ratio: number) => void;
  signal?: AbortSignal;
}

export async function sha256Hex(data: Blob): Promise<string> {
  const digest = await globalThis.crypto.subtle.digest("SHA-256", await data.arrayBuffer());
  return [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

interface MediaErrorBody {
  code?: string;
  message?: string;
}

function errorFromBody(status: number, body: unknown): MediaUploadError {
  const record = body && typeof body === "object" ? (body as MediaErrorBody) : {};
  return new MediaUploadError(record.code ?? "MEDIA_UPLOAD_FAILED", status, record.message);
}

/**
 * Uploads one file through the BFF relay (`POST /api/media/uploads`), which
 * creates a presigned session at media-service, streams the bytes to object
 * storage server-side (never exposing the presigned URL to the browser), and
 * completes the session. Resolves with the immutable `fileId` to reference
 * from business APIs.
 */
export async function uploadMediaFile(
  file: Blob & { name?: string },
  purpose: MediaPurpose,
  options: UploadMediaOptions = {},
): Promise<UploadedMedia> {
  const fileName = options.fileName ?? file.name ?? "upload.bin";
  const sha256 = options.sha256 ?? (await sha256Hex(file));
  const idempotencyKey = options.idempotencyKey ?? `media-${globalThis.crypto.randomUUID()}`;

  return new Promise<UploadedMedia>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/media/uploads", true);
    xhr.timeout = 120_000;
    xhr.setRequestHeader("Content-Type", file.type || "application/octet-stream");
    xhr.setRequestHeader("Idempotency-Key", idempotencyKey);
    xhr.setRequestHeader("X-Media-Purpose", purpose);
    xhr.setRequestHeader("X-Media-File-Name", encodeURIComponent(fileName));
    xhr.setRequestHeader("X-Media-Size", String(file.size));
    xhr.setRequestHeader("X-Media-Sha256", sha256);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) options.onProgress?.(event.loaded / event.total);
    };
    const onAbort = () => xhr.abort();
    options.signal?.addEventListener("abort", onAbort, { once: true });
    xhr.onerror = () => {
      options.signal?.removeEventListener("abort", onAbort);
      reject(new MediaUploadError("MEDIA_UPLOAD_UNAVAILABLE", 503));
    };
    xhr.ontimeout = () => {
      options.signal?.removeEventListener("abort", onAbort);
      reject(new MediaUploadError("MEDIA_UPLOAD_TIMEOUT", 504));
    };
    xhr.onload = () => {
      options.signal?.removeEventListener("abort", onAbort);
      let body: unknown;
      try {
        body = xhr.responseText ? JSON.parse(xhr.responseText) : {};
      } catch {
        body = {};
      }
      if (xhr.status >= 200 && xhr.status < 300) {
        resolve(body as UploadedMedia);
      } else {
        reject(errorFromBody(xhr.status, body));
      }
    };
    xhr.send(file);
  });
}

/**
 * Uploads every locally chosen file sequentially and returns the attachment
 * metadata enriched with the immutable media `fileId`. Attachments without a
 * local `File` keep their existing metadata untouched.
 */
export async function uploadAttachmentFiles<
  T extends { clientReference: string; fileName: string; mediaType: string },
>(
  attachments: T[],
  files: Record<string, File>,
  purposeFor: (attachment: T) => MediaPurpose,
  onProgress?: (clientReference: string, ratio: number) => void,
): Promise<Array<T & { mediaFileId?: string }>> {
  const uploaded: Array<T & { mediaFileId?: string }> = [];
  for (const attachment of attachments) {
    const file = files[attachment.clientReference];
    if (!file) {
      uploaded.push(attachment);
      continue;
    }
    try {
      const media = await uploadMediaFile(file, purposeFor(attachment), {
        onProgress: (ratio) => onProgress?.(attachment.clientReference, ratio),
      });
      uploaded.push({ ...attachment, mediaFileId: media.fileId });
    } catch (cause) {
      if (cause instanceof MediaUploadError) {
        throw new MediaUploadError(cause.code, cause.status, `${attachment.fileName}: ${cause.message}`);
      }
      throw cause;
    }
  }
  return uploaded;
}

/**
 * Resolves a short-lived presigned view URL for an uploaded file through the
 * BFF relay (used where a business API still expects a media URL).
 */
export async function fetchMediaViewUrl(fileId: string, expirySeconds?: number): Promise<string> {
  const suffix = expirySeconds ? `?expirySeconds=${encodeURIComponent(String(expirySeconds))}` : "";
  const response = await fetch(`/api/media/${encodeURIComponent(fileId)}/view-url${suffix}`, {
    credentials: "same-origin",
    cache: "no-store",
  });
  const body: unknown = await response.json().catch(() => ({}));
  if (!response.ok) throw errorFromBody(response.status, body);
  const url = (body as { url?: unknown }).url;
  if (typeof url !== "string" || !url) throw new MediaUploadError("MEDIA_URL_UNAVAILABLE", 502);
  return url;
}
