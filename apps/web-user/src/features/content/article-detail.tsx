"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { contentService } from "./service";
import type { PublicArticle } from "./types";

function escapeHtml(value: string) {
  return value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\"/g, "&quot;").replace(/'/g, "&#39;");
}

function renderMarkdownSafe(markdown: string): string {
  // Minimal safe renderer: escape HTML first, then apply a tiny subset.
  const escaped = escapeHtml(markdown ?? "");
  return escaped
    .replace(/^### (.+)$/gm, "<h3>$1</h3>")
    .replace(/^## (.+)$/gm, "<h2>$1</h2>")
    .replace(/^# (.+)$/gm, "<h1>$1</h1>")
    .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
    .replace(/\*(.+?)\*/g, "<em>$1</em>")
    .replace(/`(.+?)`/g, "<code>$1</code>")
    .replace(/\n\n+/g, "</p><p>")
    .replace(/\n/g, "<br/>");
}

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
    <main style={{ maxWidth: 860, margin: "0 auto", padding: "32px 16px" }}>
      <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none" }}>← Bài viết</Link>
      <p style={{ marginTop: 20, color: "#8a6a4f", fontSize: 13 }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
      <h1 style={{ fontSize: 40, margin: "10px 0 16px", color: "#2f241d", lineHeight: 1.2 }}>{item.title}</h1>
      {item.seo?.description ? <p style={{ fontSize: 18, color: "#5f5248", lineHeight: 1.8, borderLeft: "3px solid #d8cfc4", paddingLeft: 14 }}>{item.seo.description}</p> : null}
      <article style={{ marginTop: 28, color: "#2f241d", lineHeight: 1.9, fontSize: 17 }}
        dangerouslySetInnerHTML={{ __html: `<p>${bodyHtml}</p>` }} />
    </main>
  );
}
