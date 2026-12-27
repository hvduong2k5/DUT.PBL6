"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { contentService } from "./service";
import type { PublicArticle } from "./types";

export function ArticlesList() {
  const [items, setItems] = useState<PublicArticle[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [q, setQ] = useState("");
  const [query, setQuery] = useState("");

  useEffect(() => {
    let alive = true;
    void contentService.listPublic({ page: 1, limit: 20, q: query || undefined })
      .then((data) => { if (alive) { setItems(data.items ?? []); setError(null); } })
      .catch((e: unknown) => { if (alive) setError(e instanceof Error ? e.message : "Không thể tải bài viết."); })
      .finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [query]);

  return (
    <main style={{ maxWidth: 960, margin: "0 auto", padding: "32px 16px" }}>
      <p style={{ color: "#8a6a4f", fontSize: 13, letterSpacing: 1, textTransform: "uppercase" }}>Gói Huế</p>
      <h1 style={{ fontSize: 36, margin: "8px 0 12px", color: "#2f241d" }}>Bài viết</h1>
      <p style={{ color: "#6b5b4f", marginBottom: 24 }}>Câu chuyện, kiến thức và thông tin từ Gói Huế.</p>

      <form onSubmit={(e) => { e.preventDefault(); setLoading(true); setError(null); setQuery(q.trim()); }} style={{ display: "flex", gap: 8, marginBottom: 24 }}>
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm bài viết..." aria-label="Tìm bài viết"
          style={{ flex: 1, padding: "10px 12px", border: "1px solid #d8cfc4", borderRadius: 4, background: "#fffdfa" }} />
        <button type="submit" style={{ padding: "10px 16px", border: "1px solid #8a5a3a", background: "#8a5a3a", color: "#fff", borderRadius: 4, cursor: "pointer" }}>Tìm</button>
      </form>

      {loading ? <p style={{ color: "#6b5b4f" }}>Đang tải bài viết...</p> : null}
      {!loading && error ? (
        <div style={{ padding: 16, border: "1px solid #e6d8cf", background: "#fff8f6", borderRadius: 4 }}>
          <p style={{ margin: 0, color: "#8a3b2e" }}>{error}</p>
          <button type="button" onClick={() => { setLoading(true); setError(null); setQuery((v) => `${v}`); }} style={{ marginTop: 10, padding: "8px 12px" }}>Thử lại</button>
        </div>
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <div style={{ padding: 24, border: "1px dashed #d8cfc4", borderRadius: 4, color: "#6b5b4f" }}>Chưa có bài viết nào.</div>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <div style={{ display: "grid", gap: 16 }}>
          {items.map((item) => (
            <article key={item.id} style={{ padding: 20, border: "1px solid #e7ddd1", background: "#fffdfa", borderRadius: 4 }}>
              <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12 }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
              <h2 style={{ margin: "8px 0", fontSize: 24 }}>
                <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ color: "#2f241d", textDecoration: "none" }}>{item.title}</Link>
              </h2>
              {item.seo?.description ? <p style={{ margin: 0, color: "#5f5248", lineHeight: 1.7 }}>{item.seo.description}</p> : null}
              <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ display: "inline-block", marginTop: 12, color: "#8a5a3a" }}>Đọc bài →</Link>
            </article>
          ))}
        </div>
      ) : null}
    </main>
  );
}
