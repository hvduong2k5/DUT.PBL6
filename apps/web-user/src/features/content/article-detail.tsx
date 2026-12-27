"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { contentService } from "./service";
import type { PublicArticle } from "./types";
import { renderMarkdownSafe } from "./markdown";

export function ArticleDetail({ slug }: { slug: string }) {
  const [item, setItem] = useState<PublicArticle | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState(false);

  useEffect(() => {
    let alive = true;
    void contentService.getPublic(slug)
      .then((data) => { if (alive) { setItem(data); setError(null); setNotFound(false); } })
      .catch((e: unknown) => {
        if (!alive) return;
        const status = (e as { status?: number })?.status;
        if (status === 404) { setNotFound(true); setError(null); }
        else { setError(e instanceof Error ? e.message : "Không thể tải bài viết."); setNotFound(false); }
      })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [slug]);

  if (loading) return <main style={{ maxWidth: 860, margin: "0 auto", padding: "32px 16px" }}><p>Đang tải bài viết...</p></main>;
  if (notFound) return <main style={{ maxWidth: 860, margin: "0 auto", padding: "32px 16px" }}><h1>Không tìm thấy bài viết</h1><p>Bài viết không tồn tại hoặc chưa được xuất bản.</p><Link href="/bai-viet" style={{ color: "#8a5a3a" }}>← Quay lại danh sách</Link></main>;
  if (error || !item) return <main style={{ maxWidth: 860, margin: "0 auto", padding: "32px 16px" }}><h1>Chưa thể tải bài viết</h1><p style={{ color: "#8a3b2e" }}>{error}</p><Link href="/bai-viet" style={{ color: "#8a5a3a" }}>← Quay lại danh sách</Link></main>;

  const bodyHtml = renderMarkdownSafe(item.body || "");

  return (
    <main style={{ maxWidth: 900, margin: "0 auto", padding: "28px 16px 56px" }}>
      <div style={{ display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap", marginBottom: 18, fontSize: 14 }}>
        <Link href="/" style={{ color: "#8a5a3a", textDecoration: "none" }}>Trang chủ</Link>
        <span style={{ color: "#b8a99a" }}>/</span>
        <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none" }}>Bài viết</Link>
        <span style={{ color: "#b8a99a" }}>/</span>
        <span style={{ color: "#6b5b4f" }}>{item.category || "Chi tiết"}</span>
      </div>

      <header style={{ padding: "28px 24px", background: "linear-gradient(180deg,#fcf8f2 0%,#fffdfa 100%)", border: "1px solid #eadfce", borderRadius: 8, marginBottom: 24 }}>
        <p style={{ margin: 0, color: "#8a6a4f", fontSize: 13, letterSpacing: 0.4, textTransform: "uppercase" }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
        <h1 style={{ fontSize: "clamp(30px,5vw,46px)", margin: "12px 0 14px", color: "#2f241d", lineHeight: 1.2 }}>{item.title}</h1>
        {item.seo?.description ? <p style={{ margin: 0, fontSize: 18, color: "#5f5248", lineHeight: 1.8, maxWidth: 760 }}>{item.seo.description}</p> : null}
      </header>

      {item.media?.filter((m) => m.kind === "image" && m.file_id).length ? (
        <div style={{ marginBottom: 24, display: "grid", gap: 12 }}>
          {item.media.filter((m) => m.kind === "image" && m.file_id).map((m) => (
            <figure key={m.file_id} style={{ margin: 0 }}>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={`/api/content/media/${encodeURIComponent(m.file_id)}`} alt={m.alt || item.title} style={{ width: "100%", maxHeight: 520, objectFit: "cover", borderRadius: 8, border: "1px solid #eadfce", display: "block" }} loading="lazy" />
              {m.alt ? <figcaption style={{ marginTop: 8, color: "#6b5b4f", fontSize: 14 }}>{m.alt}</figcaption> : null}
            </figure>
          ))}
        </div>
      ) : null}

      <article style={{ color: "#2f241d", lineHeight: 1.9, fontSize: 17, background: "#fffdfa", border: "1px solid #eee4d8", borderRadius: 8, padding: "24px 22px" }}
        dangerouslySetInnerHTML={{ __html: `<div>${bodyHtml}</div>` }} />

      <div style={{ marginTop: 24, display: "flex", gap: 12, flexWrap: "wrap" }}>
        <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none", padding: "10px 14px", border: "1px solid #d8cfc4", borderRadius: 4, background: "#fffdfa" }}>← Xem bài viết khác</Link>
        <Link href="/" style={{ color: "#6b5b4f", textDecoration: "none", padding: "10px 14px", border: "1px solid #e7ddd1", borderRadius: 4, background: "#fffdfa" }}>Về trang chủ</Link>
      </div>
    </main>
  );
}
