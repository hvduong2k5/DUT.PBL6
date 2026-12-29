"use client";

import { FilePicker } from "@/components/file-picker";

import { useEffect, useRef, useState } from "react";
import { adminMediaService } from "./service";
import {
  ADMIN_MEDIA_ACCEPT,
  ADMIN_MEDIA_MAX_BYTES,
  ADMIN_MEDIA_PURPOSES,
  ADMIN_MEDIA_PURPOSE_LABELS,
  AdminMediaApiError,
  type AdminMediaFile,
  type AdminMediaPurpose
} from "./types";

const STORAGE_KEY = "admin-media-files-v1";
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/iu;

const STATUS_LABELS: Record<string, string> = {
  AWAITING_UPLOAD: "Chờ tải lên",
  PROCESSING: "Đang xử lý",
  READY: "Sẵn sàng",
  PROCESSING_FAILED: "Xử lý thất bại",
  ARCHIVED: "Đã lưu trữ (đã xóa)"
};

function formatBytes(size: number): string {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
  return `${(size / 1024 / 1024).toFixed(1)} MiB`;
}

function errorMessage(cause: unknown, fallback: string): string {
  return cause instanceof AdminMediaApiError ? cause.message : fallback;
}

function loadStoredFiles(): AdminMediaFile[] {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is AdminMediaFile =>
        Boolean(item) && typeof item === "object" && UUID.test(String((item as AdminMediaFile).fileId))
    );
  } catch {
    return [];
  }
}

export function MediaWorkspace() {
  const [files, setFiles] = useState<AdminMediaFile[]>([]);
  const [purpose, setPurpose] = useState<AdminMediaPurpose>("CATALOG_PRODUCT");
  const [selected, setSelected] = useState<File | null>(null);
  const [lookupId, setLookupId] = useState("");
  const [busy, setBusy] = useState<string>("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [deleteTarget, setDeleteTarget] = useState<AdminMediaFile | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    // Browser-only convenience list; load after mount to keep SSR markup stable.
    queueMicrotask(() => setFiles(loadStoredFiles()));
  }, []);

  function remember(file: AdminMediaFile) {
    setFiles((current) => {
      const next = [file, ...current.filter((item) => item.fileId !== file.fileId)];
      try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      } catch {
        // Storage is a convenience only; the fileId remains the source of truth.
      }
      return next;
    });
  }

  async function upload() {
    if (!selected) return;
    if (selected.size > ADMIN_MEDIA_MAX_BYTES) {
      setError(`Tệp vượt quá giới hạn ${ADMIN_MEDIA_MAX_BYTES / 1024 / 1024} MiB của tải lên trực tiếp.`);
      return;
    }
    setBusy("upload");
    setError("");
    setNotice("");
    try {
      const uploaded = await adminMediaService.directUpload(selected, purpose);
      remember(uploaded);
      setNotice(`Đã tải lên ${uploaded.fileName} (mã tệp ${uploaded.fileId}, trạng thái ${STATUS_LABELS[uploaded.status] ?? uploaded.status}).`);
      setSelected(null);
      if (fileInput.current) fileInput.current.value = "";
    } catch (cause) {
      setError(errorMessage(cause, "Không thể tải tệp lên."));
    } finally {
      setBusy("");
    }
  }

  async function lookup() {
    const fileId = lookupId.trim();
    if (!UUID.test(fileId)) {
      setError("Mã tệp chưa đúng định dạng. Hãy dán đúng mã tệp đã được cấp.");
      return;
    }
    setBusy("lookup");
    setError("");
    setNotice("");
    try {
      const file = await adminMediaService.getFile(fileId);
      remember(file);
      setNotice(`Đã tìm thấy ${file.fileName} (${STATUS_LABELS[file.status] ?? file.status}).`);
      setLookupId("");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể tra cứu tệp."));
    } finally {
      setBusy("");
    }
  }

  async function refresh(file: AdminMediaFile) {
    setBusy(`refresh:${file.fileId}`);
    setError("");
    try {
      remember(await adminMediaService.getFile(file.fileId));
    } catch (cause) {
      setError(errorMessage(cause, "Không thể làm mới trạng thái tệp."));
    } finally {
      setBusy("");
    }
  }

  async function download(file: AdminMediaFile) {
    setBusy(`download:${file.fileId}`);
    setError("");
    try {
      const result = await adminMediaService.downloadUrl(file.fileId);
      const anchor = document.createElement("a");
      anchor.href = result.url;
      anchor.rel = "noopener";
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      setNotice(`Đã tạo liên kết tải xuống cho ${file.fileName} (hết hạn ${new Date(result.expiresAt).toLocaleTimeString("vi-VN")}).`);
    } catch (cause) {
      setError(errorMessage(cause, "Không thể tạo liên kết tải xuống."));
    } finally {
      setBusy("");
    }
  }

  async function confirmDelete() {
    if (!deleteTarget) return;
    setBusy(`delete:${deleteTarget.fileId}`);
    setError("");
    try {
      const archived = await adminMediaService.deleteFile(deleteTarget.fileId);
      remember(archived);
      setNotice(`Đã xóa (lưu trữ) ${archived.fileName}.`);
      setDeleteTarget(null);
    } catch (cause) {
      setError(errorMessage(cause, "Không thể xóa tệp."));
    } finally {
      setBusy("");
    }
  }

  return (
    <main className="admin-page">
      <header className="admin-page-header">
        <div>
          <nav>Quản trị <span>›</span> Danh mục <span>›</span> Thư viện ảnh &amp; tệp</nav>
          <h1>Thư viện ảnh &amp; tệp</h1>
          <p>
            Nơi lưu ảnh sản phẩm, ảnh danh mục, chứng nhận OCOP, ảnh bài viết và các tệp dùng trong nội dung.
            Tải ảnh/tệp lên tại đây hoặc ngay trong form sửa sản phẩm/danh mục/bài viết; trang này ghi nhớ các tệp đã tải lên trên trình duyệt này.
          </p>
        </div>
      </header>

      {notice ? <div className="admin-media-notice" role="status">{notice}</div> : null}
      {error ? <div className="admin-inline-error admin-media-notice" role="alert">{error}</div> : null}

      <section className="admin-media-card" aria-label="Tải ảnh hoặc tệp lên">
        <h2>Tải ảnh hoặc tệp lên</h2>
        <div className="admin-media-form">
          <label>
            Dùng cho
            <select
              value={purpose}
              onChange={(event) => {
                setPurpose(event.target.value as AdminMediaPurpose);
                setSelected(null);
                if (fileInput.current) fileInput.current.value = "";
              }}
            >
              {ADMIN_MEDIA_PURPOSES.map((item) => (
                <option key={item} value={item}>{ADMIN_MEDIA_PURPOSE_LABELS[item]}</option>
              ))}
            </select>
          </label>
          <label>
            Tệp (tối đa {ADMIN_MEDIA_MAX_BYTES / 1024 / 1024} MiB)
            <FilePicker
              inputRef={fileInput}
              accept={ADMIN_MEDIA_ACCEPT[purpose]}
              ariaLabel="Tệp tải lên thư viện"
              selectedLabel={selected?.name ?? ""}
              onChange={(event) => setSelected(event.target.files?.[0] ?? null)}
            />
          </label>
          <button
            className="admin-primary-button"
            type="button"
            disabled={!selected || busy !== ""}
            onClick={() => void upload()}
          >
            {busy === "upload" ? "Đang tải lên…" : "Tải lên"}
          </button>
        </div>
        <small>Ảnh sản phẩm/danh mục/bài viết: JPEG, PNG hoặc WebP. Chứng nhận OCOP: thêm PDF. Tệp mới cần ít phút xử lý trước khi dùng được.</small>
      </section>

      <section className="admin-media-card" aria-label="Tìm tệp theo mã">
        <h2>Tìm tệp theo mã</h2>
        <div className="admin-media-form">
          <label className="admin-media-grow">
            Mã tệp
            <input
              value={lookupId}
              onChange={(event) => setLookupId(event.target.value)}
              placeholder="Dán mã tệp đã được cấp"
            />
          </label>
          <button className="admin-secondary-button" type="button" disabled={!lookupId.trim() || busy !== ""} onClick={() => void lookup()}>
            {busy === "lookup" ? "Đang tìm…" : "Tìm tệp"}
          </button>
        </div>
      </section>

      <section className="admin-media-card" aria-label="Tệp đã biết trên trình duyệt này">
        <h2>Tệp trên trình duyệt này ({files.length})</h2>
        {files.length === 0 ? (
          <p className="admin-media-empty">Chưa có tệp nào. Hãy tải ảnh/tệp lên hoặc tìm theo mã tệp để bắt đầu.</p>
        ) : (
          <div className="admin-table-wrap">
            <table className="admin-table admin-media-table">
              <thead>
                <tr>
                  <th>Tệp</th>
                  <th>Dùng cho</th>
                  <th>Trạng thái</th>
                  <th>Kích thước</th>
                  <th>Ngày tạo</th>
                  <th>Thao tác</th>
                </tr>
              </thead>
              <tbody>
                {files.map((file) => (
                  <tr key={file.fileId}>
                    <td>
                      <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
                        {file.mediaType.startsWith("image/") && file.status === "READY" ? (
                          // eslint-disable-next-line @next/next/no-img-element
                          <img
                            src={`/api/content/media/${encodeURIComponent(file.fileId)}`}
                            alt={file.fileName || "Ảnh"}
                            style={{ width: 56, height: 56, objectFit: "cover", borderRadius: 4, border: "1px solid #eadfce", background: "#f8f4ee", flex: "0 0 auto" }}
                            loading="lazy"
                          />
                        ) : (
                          <div style={{ width: 56, height: 56, borderRadius: 4, border: "1px solid #eadfce", background: "#f8f4ee", display: "grid", placeItems: "center", color: "#8a6a4f", fontSize: 11, flex: "0 0 auto" }}>Tệp</div>
                        )}
                        <div>
                          <strong>{file.fileName || "(không tên)"}</strong>
                          <small>{file.mediaType} · {file.fileId}</small>
                        </div>
                      </div>
                    </td>
                    <td>{ADMIN_MEDIA_PURPOSE_LABELS[file.purpose as AdminMediaPurpose] ?? file.purpose}</td>
                    <td>{STATUS_LABELS[file.status] ?? file.status}</td>
                    <td>{formatBytes(file.sizeBytes)}</td>
                    <td>{file.createdAt ? new Date(file.createdAt).toLocaleString("vi-VN") : "—"}</td>
                    <td>
                      <div className="admin-media-actions">
                        <button type="button" className="admin-secondary-button" disabled={busy !== ""} onClick={() => void refresh(file)}>
                          {busy === `refresh:${file.fileId}` ? "Đang tải…" : "Làm mới"}
                        </button>
                        <button type="button" className="admin-secondary-button" onClick={() => { void navigator.clipboard?.writeText(file.fileId); setNotice(`Đã sao chép mã tệp ${file.fileId}.`); }}>
                          Sao chép mã tệp
                        </button>
                        <button
                          type="button"
                          className="admin-secondary-button"
                          disabled={busy !== "" || file.status === "ARCHIVED"}
                          onClick={() => void download(file)}
                        >
                          {busy === `download:${file.fileId}` ? "Đang tạo…" : "Tải xuống"}
                        </button>
                        <button
                          type="button"
                          className="admin-secondary-button admin-media-danger"
                          disabled={busy !== "" || file.status === "ARCHIVED"}
                          onClick={() => setDeleteTarget(file)}
                        >
                          Xóa
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {deleteTarget ? (
        <div className="admin-modal-backdrop" role="presentation">
          <div className="admin-modal" role="dialog" aria-modal="true" aria-label="Xác nhận xóa tệp">
            <header>
              <div>
                <h2>Xóa ảnh/tệp này?</h2>
                <p>{deleteTarget.fileName} · {deleteTarget.fileId}</p>
              </div>
              <button type="button" aria-label="Đóng" onClick={() => setDeleteTarget(null)}>×</button>
            </header>
            <div className="admin-action-form admin-media-confirm">
              <p>
                Tệp sẽ được đưa vào lưu trữ và không còn tải xuống được qua trang này.
                Sản phẩm, danh mục hoặc nội dung đang dùng tệp này sẽ không còn mở được tệp.
              </p>
              <footer>
                <button className="admin-secondary-button" type="button" onClick={() => setDeleteTarget(null)}>Hủy</button>
                <button
                  className="admin-primary-button"
                  type="button"
                  disabled={busy !== ""}
                  onClick={() => void confirmDelete()}
                >
                  {busy === `delete:${deleteTarget.fileId}` ? "Đang xóa…" : "Xóa tệp"}
                </button>
              </footer>
            </div>
          </div>
        </div>
      ) : null}
    </main>
  );
}
