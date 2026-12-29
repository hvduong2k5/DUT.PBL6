/** Purposes accepted by media-service (`MediaPurpose` Prisma enum). */
export type MediaPurpose =
  | "CATALOG_PRODUCT"
  | "CATALOG_CATEGORY"
  | "OCOP_CERTIFICATE"
  | "SHIPPING_VIDEO"
  | "B2B_DOCUMENT"
  | "REFUND_EVIDENCE"
  | "AVATAR";

export interface UploadedMedia {
  fileId: string;
  objectKey: string;
  bucket: string;
  status: string;
  purpose: MediaPurpose;
  fileName?: string;
  mediaType?: string;
  sizeBytes?: number;
}

export class MediaUploadError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(code: string, status: number, message?: string) {
    super(message ?? code);
    this.name = "MediaUploadError";
    this.code = code;
    this.status = status;
  }
}
