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
    <main style={{ maxWidth: 1040, margin: "0 auto", padding: "28px 16px 56px" }}>
      <div style={{ display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap", marginBottom: 18, fontSize: 14 }}>
        <Link href="/" style={{ color: "#8a5a3a", textDecoration: "none" }}>Trang chủ</Link>
        <span style={{ color: "#b8a99a" }}>/</span>
        <span style={{ color: "#6b5b4f" }}>Bài viết</span>
      </div>

      <div style={{ padding: "28px 24px", background: "linear-gradient(180deg,#fcf8f2 0%,#fffdfa 100%)", border: "1px solid #eadfce", borderRadius: 8, marginBottom: 24 }}>
        <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, letterSpacing: 0.4, textTransform: "uppercase" }}>Góc Gói Huế</p>
        <h1 style={{ fontSize: "clamp(30px,5vw,44px)", margin: "10px 0 10px", color: "#2f241d" }}>Bài viết</h1>
        <p style={{ color: "#6b5b4f", margin: 0, maxWidth: 700, lineHeight: 1.7 }}>Câu chuyện, kiến thức và thông tin từ Gói Huế. Khám phá thêm về sản phẩm, quà tặng và văn hóa Cố đô.</p>
      </div>

      <form onSubmit={(e) => { e.preventDefault(); setLoading(true); setError(null); setQuery(q.trim()); }} style={{ display: "flex", gap: 8, marginBottom: 24, flexWrap: "wrap" }}>
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Tìm bài viết..." aria-label="Tìm bài viết"
          style={{ flex: "1 1 260px", padding: "12px 14px", border: "1px solid #d8cfc4", borderRadius: 4, background: "#fffdfa" }} />
        <button type="submit" style={{ padding: "12px 18px", border: "1px solid #8a5a3a", background: "#8a5a3a", color: "#fff", borderRadius: 4, cursor: "pointer" }}>Tìm kiếm</button>
      </form>

      {loading ? <p style={{ color: "#6b5b4f" }}>Đang tải bài viết...</p> : null}
      {!loading && error ? (
        <div style={{ padding: 16, border: "1px solid #e6d8cf", background: "#fff8f6", borderRadius: 6 }}>
          <p style={{ margin: 0, color: "#8a3b2e" }}>{error}</p>
          <button type="button" onClick={() => { setLoading(true); setError(null); setQuery((v) => `${v}`); }} style={{ marginTop: 10, padding: "8px 12px" }}>Thử lại</button>
        </div>
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <div style={{ padding: 28, border: "1px dashed #d8cfc4", borderRadius: 8, color: "#6b5b4f", background: "#fffdfa" }}>
          <strong style={{ display: "block", color: "#2f241d", marginBottom: 6 }}>Chưa có bài viết phù hợp</strong>
          <span>Hãy thử từ khóa khác hoặc quay lại sau.</span>
        </div>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 18 }}>
          {items.map((item) => (
            <article key={item.id} style={{ padding: 22, border: "1px solid #e7ddd1", background: "#fffdfa", borderRadius: 8, display: "flex", flexDirection: "column" }}>
              <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, textTransform: "uppercase", letterSpacing: 0.4 }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
              <h2 style={{ margin: "10px 0", fontSize: 24, lineHeight: 1.35 }}>
                <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ color: "#2f241d", textDecoration: "none" }}>{item.title}</Link>
              </h2>
              {item.seo?.description ? <p style={{ margin: 0, color: "#5f5248", lineHeight: 1.75, flex: 1 }}>{item.seo.description}</p> : <p style={{ margin: 0, color: "#7a6a5f", lineHeight: 1.75, flex: 1 }}>Đọc bài viết để xem nội dung chi tiết.</p>}
              <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ display: "inline-block", marginTop: 16, color: "#8a5a3a", fontWeight: 600, textDecoration: "none" }}>Đọc bài →</Link>
            </article>
          ))}
        </div>
      ) : null}
    </main>
  );
}
