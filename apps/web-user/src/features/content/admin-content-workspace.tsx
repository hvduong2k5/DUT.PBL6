"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { contentService } from "./service";
import type { AdminArticle, ArticleContentInput, ContentArticleStatus } from "./types";
import { renderMarkdownSafe } from "./markdown";

const STATUS_LABEL: Record<ContentArticleStatus, string> = {
  DRAFT: "Nháp",
  PENDING: "Chờ duyệt",
  APPROVED: "Đã duyệt",
  REJECTED: "Bị từ chối",
  PUBLISHED: "Đã xuất bản",
};

function slugify(value: string) {
  return value
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/đ/g, "d")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 200);
}

function emptyInput(): ArticleContentInput {
  return {
    title: "",
    slug: "",
    body: "",
    category: "",
    seo: { title: "", description: "", keywords: [], canonical_url: "", schema: undefined },
    media: [],
  };
}

function inputFromArticle(article: AdminArticle): ArticleContentInput {
  const c = article.current_revision?.content;
  return {
    title: c?.title ?? "",
    slug: c?.slug ?? "",
    body: c?.body ?? "",
    category: c?.category ?? "",
    seo: {
      title: c?.seo?.title ?? "",
      description: c?.seo?.description ?? "",
      keywords: c?.seo?.keywords ?? [],
      canonical_url: c?.seo?.canonical_url ?? "",
      schema: c?.seo?.schema,
    },
    media: c?.media ?? [],
  };
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return <label style={{ display: "grid", gap: 6 }}><span style={{ fontSize: 13, color: "#4b3a2f", fontWeight: 600 }}>{label}</span>{children}</label>;
}
const inputStyle: React.CSSProperties = { padding: "10px 12px", border: "1px solid #d8cfc4", borderRadius: 4, background: "#fffdfa" };
const btn: React.CSSProperties = { padding: "10px 14px", border: "1px solid #8a5a3a", background: "#8a5a3a", color: "#fff", borderRadius: 4, cursor: "pointer" };
const btn2: React.CSSProperties = { padding: "10px 14px", border: "1px solid #d8cfc4", background: "#fffdfa", color: "#4b3a2f", borderRadius: 4, cursor: "pointer" };

export function ContentArticlesWorkspace() {
  const { hasPermission } = useEmployeeSession();
  const [items, setItems] = useState<AdminArticle[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");

  const [reloadKey, setReloadKey] = useState(0);
  useEffect(() => {
    let alive = true;
    void contentService.adminList({ page: 1, limit: 50, q: query || undefined, status: status || undefined })
      .then((d) => { if (alive) { setItems(d.items ?? []); setError(null); } })
      .catch((e: unknown) => { if (alive) setError(e instanceof Error ? e.message : "Không thể tải danh sách bài viết."); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [query, status, reloadKey]);

  return (
    <main style={{ maxWidth: 1200, margin: "0 auto", padding: "24px 16px" }}>
      <div style={{ display: "flex", justifyContent: "space-between", gap: 16, alignItems: "flex-start", marginBottom: 20 }}>
        <div>
          <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, textTransform: "uppercase" }}>Nội dung</p>
          <h1 style={{ margin: "6px 0", fontSize: 32, color: "#2f241d" }}>Bài viết</h1>
          <p style={{ margin: 0, color: "#6b5b4f" }}>Quản lý bài viết và quy trình duyệt/xuất bản.</p>
        </div>
        {hasPermission("CONTENT_ARTICLE_CREATE") ? <Link href="/admin/content/articles/new" style={{ ...btn, textDecoration: "none", display: "inline-block" }}>Tạo bài viết</Link> : null}
      </div>

      <div style={{ display: "flex", gap: 8, marginBottom: 16, flexWrap: "wrap" }}>
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm tiêu đề/slug..." style={{ ...inputStyle, minWidth: 260 }} />
        <select value={status} onChange={(e) => { setLoading(true); setStatus(e.target.value); }} style={inputStyle}>
          <option value="">Tất cả trạng thái</option>
          {Object.entries(STATUS_LABEL).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
        <button type="button" style={btn2} onClick={() => { setLoading(true); setError(null); setQuery(q.trim()); }}>Lọc</button>
        <button type="button" style={btn2} onClick={() => { setLoading(true); setError(null); setQ(""); setQuery(""); setStatus(""); }}>Xóa lọc</button>
      </div>

      {loading ? <p>Đang tải...</p> : null}
      {!loading && error ? <div style={{ padding: 14, border: "1px solid #e6d8cf", background: "#fff8f6", color: "#8a3b2e" }}>{error} <button type="button" onClick={() => { setLoading(true); setError(null); setReloadKey((k) => k + 1); }} style={{ marginLeft: 8 }}>Thử lại</button></div> : null}
      {!loading && !error && items.length === 0 ? <div style={{ padding: 20, border: "1px dashed #d8cfc4", color: "#6b5b4f" }}>Chưa có bài viết.</div> : null}
      {!loading && !error && items.length > 0 ? (
        <div style={{ overflowX: "auto" }}>
          <table style={{ width: "100%", borderCollapse: "collapse", background: "#fffdfa" }}>
            <thead>
              <tr style={{ textAlign: "left", borderBottom: "1px solid #d8cfc4" }}>
                <th style={{ padding: 10 }}>Tiêu đề</th>
                <th style={{ padding: 10 }}>Slug</th>
                <th style={{ padding: 10 }}>Trạng thái</th>
                <th style={{ padding: 10 }}>Hiển thị</th>
                <th style={{ padding: 10 }}>Cập nhật</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => {
                const c = item.current_revision?.content;
                const st = item.current_revision?.status;
                return (
                  <tr key={item.id} style={{ borderBottom: "1px solid #efe7dc" }}>
                    <td style={{ padding: 10 }}><Link href={`/admin/content/articles/${item.id}`} style={{ color: "#6b3f2a", fontWeight: 600 }}>{c?.title || "(Chưa có tiêu đề)"}</Link></td>
                    <td style={{ padding: 10, color: "#6b5b4f" }}>{c?.slug}</td>
                    <td style={{ padding: 10 }}>{st ? STATUS_LABEL[st] : "—"}</td>
                    <td style={{ padding: 10 }}>{item.visible ? "Đang hiển thị" : "Ẩn"}</td>
                    <td style={{ padding: 10, color: "#6b5b4f" }}>{new Date(item.updated_at).toLocaleString("vi-VN")}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : null}
    </main>
  );
}

export function ContentArticleEditor({ mode, id }: { mode: "create" | "edit"; id?: string }) {
  const router = useRouter();
  const { hasPermission } = useEmployeeSession();
  const [article, setArticle] = useState<AdminArticle | null>(null);
  const [input, setInput] = useState<ArticleContentInput>(emptyInput());
  const [keywords, setKeywords] = useState("");
  const [loading, setLoading] = useState(mode === "edit");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [reason, setReason] = useState("");
  const [showPreview, setShowPreview] = useState(true);
  const [uploading, setUploading] = useState(false);
  const [mediaFile, setMediaFile] = useState<File | null>(null);
  const [mediaAlt, setMediaAlt] = useState("");
  const [manualFileId, setManualFileId] = useState("");

  const [reloadKey, setReloadKey] = useState(0);
  useEffect(() => {
    if (mode !== "edit" || !id) return;
    let alive = true;
    void contentService.adminGet(id)
      .then((data) => { if (!alive) return; setArticle(data); const next = inputFromArticle(data); setInput(next); setKeywords((next.seo.keywords ?? []).join(", ")); setError(null); })
      .catch((e) => { if (alive) setError(e instanceof Error ? e.message : "Không thể tải bài viết."); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [mode, id, reloadKey]);

  const canEdit = mode === "create" ? hasPermission("CONTENT_ARTICLE_CREATE") : hasPermission("CONTENT_ARTICLE_EDIT");
  const status = article?.current_revision?.status;

  const normalized = useMemo<ArticleContentInput>(() => ({
    ...input,
    seo: {
      ...input.seo,
      keywords: keywords.split(",").map((s) => s.trim()).filter(Boolean),
    },
  }), [input, keywords]);

  const save = async () => {
    setSaving(true); setError(null); setNotice(null);
    try {
      if (mode === "create") {
        const created = await contentService.adminCreate(normalized);
        setNotice("Đã tạo bản nháp bài viết.");
        router.push(`/admin/content/articles/${created.id}`);
        router.refresh();
      } else if (id && article) {
        const updated = await contentService.adminUpdate(id, article.version, normalized);
        setArticle(updated);
        setInput(inputFromArticle(updated));
        setKeywords((inputFromArticle(updated).seo.keywords ?? []).join(", "));
        setNotice("Đã lưu thay đổi.");
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "Không thể lưu bài viết.");
    } finally { setSaving(false); }
  };

  const doAction = async (action: "submit" | "approve" | "reject" | "publish" | "hide" | "restore") => {
    if (!id || !article) return;
    if (action === "reject" && !reason.trim()) { setError("Cần nhập lý do khi từ chối."); return; }
    setSaving(true); setError(null); setNotice(null);
    try {
      const updated = await contentService.adminAction(id, action, article.version, reason.trim() || undefined);
      setArticle(updated);
      setInput(inputFromArticle(updated));
      setKeywords((inputFromArticle(updated).seo.keywords ?? []).join(", "));
      setReason("");
      setNotice("Đã cập nhật trạng thái bài viết.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "Không thể thực hiện thao tác.");
    } finally { setSaving(false); }
  };

  const actionButtons = () => {
    if (!article || !status) return null;
    const buttons: Array<{ action: "submit"|"approve"|"reject"|"publish"|"hide"|"restore"; label: string; perm: string; show: boolean }> = [
      { action: "submit", label: "Gửi duyệt", perm: "CONTENT_ARTICLE_SUBMIT", show: status === "DRAFT" || status === "REJECTED" },
      { action: "approve", label: "Phê duyệt", perm: "CONTENT_ARTICLE_APPROVE", show: status === "PENDING" },
      { action: "reject", label: "Từ chối", perm: "CONTENT_ARTICLE_REJECT", show: status === "PENDING" },
      { action: "publish", label: "Xuất bản", perm: "CONTENT_ARTICLE_PUBLISH", show: status === "APPROVED" },
      { action: "hide", label: "Ẩn bài", perm: "CONTENT_ARTICLE_HIDE", show: article.visible },
      { action: "restore", label: "Khôi phục hiển thị", perm: "CONTENT_ARTICLE_PUBLISH", show: !article.visible && !!article.published_revision_id },
    ];
    return <div style={{ display: "flex", gap: 8, flexWrap: "wrap", marginTop: 12 }}>
      {buttons.filter((b) => b.show && hasPermission(b.perm as "CONTENT_ARTICLE_VIEW")).map((b) => (
        <button key={b.action} type="button" style={btn2} disabled={saving} onClick={() => void doAction(b.action)}>{b.label}</button>
      ))}
    </div>;
  };

  if (loading) return <main style={{ padding: 24 }}><p>Đang tải...</p></main>;

  return (
    <main style={{ maxWidth: 1100, margin: "0 auto", padding: "24px 16px" }}>
      <div style={{ marginBottom: 18 }}>
        <Link href="/admin/content/articles" style={{ color: "#8a5a3a", textDecoration: "none" }}>← Danh sách bài viết</Link>
        <h1 style={{ margin: "10px 0 6px", fontSize: 32, color: "#2f241d" }}>{mode === "create" ? "Tạo bài viết" : "Chi tiết bài viết"}</h1>
        {article ? <p style={{ margin: 0, color: "#6b5b4f" }}>Trạng thái: <strong>{STATUS_LABEL[status!]}</strong> · Version: {article.version} · {article.visible ? "Đang hiển thị công khai" : "Không hiển thị công khai"}</p> : null}
      </div>

      {error ? <div style={{ padding: 12, marginBottom: 12, border: "1px solid #e6d8cf", background: "#fff8f6", color: "#8a3b2e" }}>{error}</div> : null}
      {notice ? <div style={{ padding: 12, marginBottom: 12, border: "1px solid #d7e4d4", background: "#f6fbf4", color: "#3f6a42" }}>{notice}</div> : null}

      <div style={{ display: "grid", gap: 14, background: "#fffdfa", border: "1px solid #e7ddd1", padding: 18, borderRadius: 4 }}>
        <Field label="Tiêu đề"><input style={inputStyle} value={input.title} onChange={(e) => { const title = e.target.value; setInput((p) => ({ ...p, title, seo: { ...p.seo, title: p.seo.title || title } })); if (mode === "create" && !input.slug) setInput((p) => ({ ...p, slug: slugify(title) })); }} /></Field>
        <Field label="Slug"><input style={inputStyle} value={input.slug} onChange={(e) => setInput((p) => ({ ...p, slug: e.target.value }))} placeholder="vd: qua-tet-hue" /></Field>
        <Field label="Danh mục"><input style={inputStyle} value={input.category} onChange={(e) => setInput((p) => ({ ...p, category: e.target.value }))} /></Field>
        <div style={{ display: "grid", gap: 10 }}>
          <div style={{ display: "flex", justifyContent: "space-between", gap: 10, alignItems: "center", flexWrap: "wrap" }}>
            <span style={{ fontSize: 13, color: "#4b3a2f", fontWeight: 600 }}>Nội dung (Markdown/text)</span>
            <button type="button" style={{ ...btn2, padding: "6px 10px" }} onClick={() => setShowPreview((v) => !v)}>{showPreview ? "Ẩn xem trước" : "Xem trước"}</button>
          </div>
          <textarea style={{ ...inputStyle, minHeight: 260, fontFamily: "inherit" }} value={input.body} onChange={(e) => setInput((p) => ({ ...p, body: e.target.value }))} placeholder={"Ví dụ: ![Tên ảnh](https://.../image.webp)"} />
          {showPreview ? (
            <div style={{ border: "1px solid #eadfce", borderRadius: 6, background: "#fffdfa", padding: 16 }}>
              <div style={{ fontSize: 12, color: "#8a6a4f", textTransform: "uppercase", marginBottom: 10, letterSpacing: 0.4 }}>Xem trước</div>
              {input.body.trim() ? (
                <div style={{ color: "#2f241d", lineHeight: 1.8 }} dangerouslySetInnerHTML={{ __html: `<div>${renderMarkdownSafe(input.body)}</div>` }} />
              ) : <p style={{ margin: 0, color: "#7a6a5f" }}>Nhập nội dung để xem trước. Hỗ trợ ảnh markdown: <code>![Mô tả](https://...)</code></p>}
            </div>
          ) : null}
        </div>
        <Field label="SEO title"><input style={inputStyle} value={input.seo.title} onChange={(e) => setInput((p) => ({ ...p, seo: { ...p.seo, title: e.target.value } }))} /></Field>
        <Field label="SEO description"><textarea style={{ ...inputStyle, minHeight: 80 }} value={input.seo.description} onChange={(e) => setInput((p) => ({ ...p, seo: { ...p.seo, description: e.target.value } }))} /></Field>
        <Field label="SEO keywords (phân cách dấu phẩy)"><input style={inputStyle} value={keywords} onChange={(e) => setKeywords(e.target.value)} /></Field>
        <Field label="Canonical URL"><input style={inputStyle} value={input.seo.canonical_url} onChange={(e) => setInput((p) => ({ ...p, seo: { ...p.seo, canonical_url: e.target.value } }))} placeholder="https://..." /></Field>

        <div style={{ display: "grid", gap: 10 }}>
          <span style={{ fontSize: 13, color: "#4b3a2f", fontWeight: 600 }}>Ảnh bài viết (media)</span>
          <p style={{ margin: 0, color: "#6b5b4f", fontSize: 13 }}>Tải ảnh lên thư viện (mục đích Ảnh bài viết) hoặc dán mã tệp (fileId) đã có. Ảnh sẽ gắn vào bài qua <code>media[]</code>.</p>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
            <input type="file" accept="image/jpeg,image/png,image/webp" onChange={(e) => setMediaFile(e.target.files?.[0] ?? null)} />
            <input style={{ ...inputStyle, minWidth: 220 }} value={mediaAlt} onChange={(e) => setMediaAlt(e.target.value)} placeholder="Mô tả ảnh (alt)" />
            <button type="button" style={btn2} disabled={uploading || !mediaFile} onClick={async () => {
              if (!mediaFile) return;
              setUploading(true); setError(null); setNotice(null);
              try {
                const form = new FormData();
                form.set("purpose", "CONTENT_ARTICLE");
                form.set("file", mediaFile);
                const res = await fetch("/api/admin/media/direct-upload", { method: "POST", body: form, credentials: "include" });
                const data = await res.json().catch(() => ({} as Record<string, unknown>)) as Record<string, unknown>;
                if (!res.ok) throw new Error(typeof data.message === "string" ? data.message : "Không thể tải ảnh lên.");
                const fileId = typeof data.fileId === "string" ? data.fileId : "";
                if (!fileId) throw new Error("Phản hồi media không có fileId.");
                setInput((p) => ({ ...p, media: [...p.media, { file_id: fileId, alt: mediaAlt.trim(), kind: "image" as const }] }));
                setMediaFile(null); setMediaAlt(""); setNotice("Đã tải ảnh lên và gắn vào bài viết.");
              } catch (e) { setError(e instanceof Error ? e.message : "Không thể tải ảnh lên."); }
              finally { setUploading(false); }
            }}>{uploading ? "Đang tải..." : "Tải ảnh lên"}</button>
          </div>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
            <input style={{ ...inputStyle, minWidth: 320 }} value={manualFileId} onChange={(e) => setManualFileId(e.target.value)} placeholder="Dán mã tệp (fileId) có sẵn" />
            <button type="button" style={btn2} onClick={() => {
              const id = manualFileId.trim();
              if (!id) return;
              setInput((p) => ({ ...p, media: [...p.media, { file_id: id, alt: mediaAlt.trim(), kind: "image" as const }] }));
              setManualFileId("");
              setNotice("Đã thêm ảnh từ mã tệp.");
            }}>Thêm bằng mã tệp</button>
          </div>
          {input.media.length > 0 ? (
            <div style={{ display: "grid", gap: 10 }}>
              {input.media.map((m, idx) => (
                <div key={`${m.file_id}-${idx}`} style={{ display: "grid", gap: 8, padding: 12, border: "1px solid #eadfce", borderRadius: 6, background: "#fff" }}>
                  <div style={{ display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap" }}>
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src={`/api/content/media/${encodeURIComponent(m.file_id)}`} alt={m.alt || "Ảnh bài viết"} style={{ width: 120, height: 80, objectFit: "cover", borderRadius: 4, border: "1px solid #eadfce", background: "#f8f4ee" }} />
                    <div style={{ flex: 1, minWidth: 220 }}>
                      <div style={{ fontSize: 12, color: "#6b5b4f" }}>Mã tệp</div>
                      <code style={{ fontSize: 12, wordBreak: "break-all" }}>{m.file_id}</code>
                    </div>
                    <button type="button" style={btn2} onClick={() => navigator.clipboard?.writeText(m.file_id)}>Sao chép mã tệp</button>
                    <button type="button" style={btn2} onClick={() => setInput((p) => ({ ...p, media: p.media.filter((_, i) => i !== idx) }))}>Xóa</button>
                  </div>
                  <label style={{ display: "grid", gap: 4 }}>
                    <span style={{ fontSize: 12, color: "#6b5b4f" }}>Alt</span>
                    <input style={inputStyle} value={m.alt} onChange={(e) => setInput((p) => ({ ...p, media: p.media.map((x, i) => i === idx ? { ...x, alt: e.target.value } : x) }))} />
                  </label>
                </div>
              ))}
            </div>
          ) : <div style={{ padding: 12, border: "1px dashed #d8cfc4", color: "#6b5b4f", background: "#fffdfa" }}>Chưa có ảnh nào.</div>}
        </div>

        <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          {canEdit ? <button type="button" style={btn} disabled={saving} onClick={() => void save()}>{saving ? "Đang lưu..." : mode === "create" ? "Tạo bản nháp" : "Lưu thay đổi"}</button> : null}
          {mode === "edit" ? <button type="button" style={btn2} disabled={saving} onClick={() => { setLoading(true); setError(null); setReloadKey((k) => k + 1); }}>Tải lại</button> : null}
        </div>
      </div>

      {mode === "edit" && article ? (
        <div style={{ marginTop: 18, background: "#fffdfa", border: "1px solid #e7ddd1", padding: 18, borderRadius: 4 }}>
          <h2 style={{ marginTop: 0, fontSize: 22 }}>Quy trình biên tập</h2>
          <p style={{ color: "#6b5b4f", marginTop: 0 }}>Thao tác cần đúng quyền và đúng trạng thái. Khi từ chối cần nhập lý do.</p>
          <Field label="Lý do (dùng khi từ chối/ẩn)"><textarea style={{ ...inputStyle, minHeight: 70 }} value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          {actionButtons()}
        </div>
      ) : null}
    </main>
  );
}
