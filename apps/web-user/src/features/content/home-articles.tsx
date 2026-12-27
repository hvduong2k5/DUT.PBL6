"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { contentService } from "./service";
import type { PublicArticle } from "./types";

export function HomeArticles() {
  const [items, setItems] = useState<PublicArticle[]>([]);

  useEffect(() => {
    let alive = true;
    void contentService.listPublic({ page: 1, limit: 3 })
      .then((data) => { if (alive) setItems((data.items ?? []).slice(0, 3)); })
      .catch(() => { /* homepage section fails silently */ });
    return () => { alive = false; };
  }, []);

  if (items.length === 0) return null;

  return (
    <section className="gh-home-section" aria-labelledby="gh-articles-title">
      <div className="gh-container">
        <div className="gh-section-header" style={{ display: "flex", justifyContent: "space-between", gap: 16, alignItems: "end", flexWrap: "wrap" }}>
          <div>
            <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, letterSpacing: 1, textTransform: "uppercase" }}>Góc Gói Huế</p>
            <h2 id="gh-articles-title" style={{ margin: "8px 0 0", fontSize: 32, color: "#2f241d" }}>Bài viết mới</h2>
          </div>
          <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none", fontWeight: 600 }}>Xem tất cả bài viết →</Link>
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: 16, marginTop: 20 }}>
          {items.map((item) => (
            <article key={item.id} style={{ padding: 18, border: "1px solid #e7ddd1", background: "#fffdfa", borderRadius: 4 }}>
              <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12 }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
              <h3 style={{ margin: "8px 0", fontSize: 20, lineHeight: 1.4 }}>
                <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ color: "#2f241d", textDecoration: "none" }}>{item.title}</Link>
              </h3>
              {item.seo?.description ? <p style={{ margin: 0, color: "#5f5248", lineHeight: 1.7, fontSize: 14 }}>{item.seo.description}</p> : null}
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
