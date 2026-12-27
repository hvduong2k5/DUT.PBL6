/**
 * Thư viện ảnh & tệp (admin media file management) over the media-service HTTP API
 * (`POST /api/v1/media/direct-upload`, `GET /api/v1/media/{fileId}`,
 * `GET /api/v1/media/{fileId}/download-url`, `DELETE /api/v1/media/{fileId}`),
 * relayed through the `/api/admin/media` BFF.
 *
 * Only purposes whose upload/manage rule in media-service is the
 * CATALOG_MANAGE grant are offered here, so the workspace gate and the
 * backend authorization rule stay the same. media-service has no list
 * endpoint: the workspace tracks files uploaded or looked up in this
 * browser and can resolve any file by its immutable fileId.
 */
export const ADMIN_MEDIA_PURPOSES = ["CATALOG_PRODUCT", "CATALOG_CATEGORY", "OCOP_CERTIFICATE", "CONTENT_ARTICLE"] as const;
export type AdminMediaPurpose = (typeof ADMIN_MEDIA_PURPOSES)[number];

export const ADMIN_MEDIA_PURPOSE_LABELS: Record<AdminMediaPurpose, string> = {
  CATALOG_PRODUCT: "Ảnh sản phẩm",
  CATALOG_CATEGORY: "Ảnh danh mục",
  OCOP_CERTIFICATE: "Chứng nhận OCOP",
  CONTENT_ARTICLE: "Ảnh bài viết"
};

/** MIME allowlist mirrored from media-service ALLOWED_MIME_TYPES_BY_PURPOSE. */
export const ADMIN_MEDIA_ACCEPT: Record<AdminMediaPurpose, string> = {
  CATALOG_PRODUCT: "image/jpeg,image/png,image/webp",
  CATALOG_CATEGORY: "image/jpeg,image/png,image/webp",
  OCOP_CERTIFICATE: "application/pdf,image/jpeg,image/png,image/webp",
  CONTENT_ARTICLE: "image/jpeg,image/png,image/webp"
};

/** Direct upload buffers the file in memory on both hops; cap it in the BFF. */
export const ADMIN_MEDIA_MAX_BYTES = 25 * 1024 * 1024;

export interface AdminMediaFile {
  fileId: string;
  fileName: string;
  mediaType: string;
  sizeBytes: number;
  purpose: string;
  accessLevel: string;
  status: string;
  sha256Checksum: string | null;
  /** Storage key, only returned to catalog managers so an uploaded image can be attached to a product/category. */
  objectKey?: string;
  createdAt: string;
  updatedAt: string;
}

export interface AdminMediaDownloadUrl {
  fileId: string;
  url: string;
  disposition: string;
  expiresAt: string;
}

export class AdminMediaApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string
  ) {
    super(message);
    this.name = "AdminMediaApiError";
  }
}
