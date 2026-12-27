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
    <section className="gh-home-section" aria-labelledby="gh-articles-title" style={{ background: "linear-gradient(180deg,#fcf8f2 0%,#fff 100%)", padding: "clamp(36px,5vw,64px) 0" }}>
      <div className="gh-container">
        <div style={{ display: "flex", justifyContent: "space-between", gap: 16, alignItems: "end", flexWrap: "wrap", marginBottom: 22 }}>
          <div>
            <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, letterSpacing: 1, textTransform: "uppercase" }}>Góc Gói Huế</p>
            <h2 id="gh-articles-title" style={{ margin: "8px 0 6px", fontSize: "clamp(28px,4vw,38px)", color: "#2f241d" }}>Bài viết mới</h2>
            <p style={{ margin: 0, color: "#6b5b4f", maxWidth: 620, lineHeight: 1.7 }}>Câu chuyện, kiến thức và cảm hứng quà tặng từ Gói Huế.</p>
          </div>
          <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none", fontWeight: 600, border: "1px solid #d8cfc4", padding: "10px 14px", borderRadius: 4, background: "#fffdfa" }}>Xem tất cả bài viết →</Link>
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 18 }}>
          {items.map((item) => (
            <article key={item.id} style={{ padding: 22, border: "1px solid #e7ddd1", background: "#fffdfa", borderRadius: 10, boxShadow: "0 6px 18px rgba(47,36,29,0.04)", display: "flex", flexDirection: "column" }}>
              <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, textTransform: "uppercase", letterSpacing: 0.4 }}>{item.category || "Bài viết"}{item.published_at ? ` · ${new Date(item.published_at).toLocaleDateString("vi-VN")}` : ""}</p>
              <h3 style={{ margin: "10px 0", fontSize: 22, lineHeight: 1.35 }}>
                <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ color: "#2f241d", textDecoration: "none" }}>{item.title}</Link>
              </h3>
              {item.seo?.description ? <p style={{ margin: 0, color: "#5f5248", lineHeight: 1.75, fontSize: 14, flex: 1 }}>{item.seo.description}</p> : <p style={{ margin: 0, color: "#7a6a5f", lineHeight: 1.75, fontSize: 14, flex: 1 }}>Khám phá câu chuyện mới từ Gói Huế.</p>}
              <Link href={`/bai-viet/${encodeURIComponent(item.slug)}`} style={{ display: "inline-block", marginTop: 16, color: "#8a5a3a", fontWeight: 600, textDecoration: "none" }}>Đọc bài →</Link>
            </article>
          ))}
        </div>
      </div>
    </section>
  );
}
