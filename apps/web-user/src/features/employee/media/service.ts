import {
  AdminMediaApiError,
  type AdminMediaDownloadUrl,
  type AdminMediaFile,
  type AdminMediaPurpose
} from "./types";

async function parse<T>(response: Response): Promise<T> {
  const payload = (response.headers.get("content-type") ?? "").includes("application/json")
    ? await response.json().catch(() => ({}))
    : {};
  if (!response.ok) {
    throw new AdminMediaApiError(
      response.status,
      typeof payload.code === "string" ? payload.code : "MEDIA_REQUEST_FAILED",
      typeof payload.message === "string" ? payload.message : "Không thể xử lý yêu cầu thư viện ảnh & tệp.",
      typeof payload.requestId === "string" ? payload.requestId : undefined
    );
  }
  return payload as T;
}

function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  return fetch(`/api/admin/media${path}`, {
    cache: "no-store",
    credentials: "include",
    headers: { Accept: "application/json" },
    ...init
  }).then((response) => parse<T>(response));
}

export const adminMediaService = {
  /** Direct multipart upload relayed by the BFF to media-service direct-upload. */
  directUpload(file: File, purpose: AdminMediaPurpose): Promise<AdminMediaFile> {
    const form = new FormData();
    form.set("purpose", purpose);
    form.set("file", file, file.name);
    return request<AdminMediaFile>("/direct-upload", { method: "POST", body: form });
  },
  getFile(fileId: string): Promise<AdminMediaFile> {
    return request<AdminMediaFile>(`/files/${encodeURIComponent(fileId)}`);
  },
  downloadUrl(fileId: string): Promise<AdminMediaDownloadUrl> {
    return request<AdminMediaDownloadUrl>(`/files/${encodeURIComponent(fileId)}/download-url`);
  },
  /** Soft delete: media-service archives the file (status ARCHIVED). */
  deleteFile(fileId: string): Promise<AdminMediaFile> {
    return request<AdminMediaFile>(`/files/${encodeURIComponent(fileId)}`, { method: "DELETE" });
  }
};
