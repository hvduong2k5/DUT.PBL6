"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Motif } from "@/components/heritage/motif";
import { ProductImage } from "@/components/product/product-image";
import { contentService } from "./service";
import type { PublicArticle } from "./types";

function StoryFallback() {
  return (
    <>
      <div className="gh-story__grid">
        <div className="gh-story__copy">
          <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, letterSpacing: 1, textTransform: "uppercase" }}>Góc Gói Huế</p>
          <h2 id="gh-story-title" style={{ marginTop: 10 }}>Bên chén trà Huế</h2>
          <div className="gh-story__rule" aria-hidden="true" />
          <p>Thưởng chén trà Huế, cảm nhận hương vị thanh dịu và nét tinh tế trong những thức quà mộc mạc của cố đô.</p>
          <p className="gh-story__muted">Một miếng mè xửng dẻo thơm mùi mạch nha, nhấp cùng ngụm trà sen ấm nóng — lời mời thong thả ngồi lại, kể nhau nghe đôi chuyện xứ kinh kỳ.</p>
          <Link className="gh-btn gh-btn--paper" href="/products?category=tra-hue">Khám phá Trà Huế <span className="gh-btn__arrow" aria-hidden="true">→</span></Link>
        </div>
        <div className="gh-frame-plaque gh-story__photo">
          <ProductImage width={900} height={620} sizes="(max-width: 960px) 100vw, 50vw" src="/images/heritage/photos/story-tra-hue.jpg" alt="Bàn tay rót trà Huế từ ấm sứ hoa lam bên đĩa mè xửng" />
        </div>
      </div>
      <div className="gh-story__grid gh-story__grid--reverse">
        <div className="gh-frame-plaque gh-story__photo">
          <ProductImage width={900} height={620} sizes="(max-width: 960px) 100vw, 50vw" src="/images/heritage/photos/story-nha-ruong.jpg" alt="Hiên nhà rường gỗ cổ truyền xứ Huế ngập nắng" />
        </div>
        <div className="gh-story__copy">
          <span className="gh-kicker">Di sản kiến trúc &amp; ẩm thực</span>
          <h2>Thức quà từ Huế</h2>
          <div className="gh-story__rule" aria-hidden="true" />
          <p>Gói Huế mang đến những thức quà mộc mạc mà tinh tế của xứ Huế: mè xửng dẻo thơm, trà Huế thanh dịu và những món quà biếu trang nhã.</p>
          <p className="gh-story__muted">Mỗi hộp quà lấy cảm hứng từ nếp giấy Dó thủ công, nhịp mái hiên nhà rường và cổng thành cổ kính.</p>
          <Link className="gh-btn gh-btn--brown gh-btn--fold" href="/products?category=hop-qua">Chọn hộp quà biếu <span className="gh-btn__arrow" aria-hidden="true">→</span></Link>
        </div>
      </div>
    </>
  );
}

export function HomeStoryArticles() {
  const [items, setItems] = useState<PublicArticle[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let alive = true;
    void contentService.listPublic({ page: 1, limit: 3 })
      .then((data) => { if (alive) setItems((data.items ?? []).slice(0, 3)); })
      .catch(() => { /* fallback to static story */ })
      .finally(() => { if (alive) setLoaded(true); });
    return () => { alive = false; };
  }, []);

  const hasArticles = loaded && items.length > 0;

  return (
    <section className="gh-story" id="heritage-story" aria-labelledby="gh-story-title">
      <Motif name="02-canh-hoa" className="gh-story__blossom" />
      <Motif name="01-hien-nha" className="gh-story__veranda" />
      <Motif name="10-tuong-thanh" className="gh-story__wall" />
      <Motif name="12-hoa-sen-cung-dinh-phai" className="gh-story__lotus" />
      <div className="gh-wrap">
        <div style={{ display: "flex", justifyContent: "space-between", gap: 16, alignItems: "end", flexWrap: "wrap", marginBottom: 24 }}>
          <div style={{ maxWidth: 720 }}>
            <p style={{ margin: 0, color: "#8a6a4f", fontSize: 12, letterSpacing: 1, textTransform: "uppercase" }}>Chuyện Huế</p>
            <h2 id="gh-story-title" style={{ margin: "10px 0 10px", fontSize: "clamp(30px,4vw,42px)", color: "#2f241d" }}>Câu chuyện từ Cố đô</h2>
            <p style={{ margin: 0, color: "#5f5248", lineHeight: 1.8 }}>
              Những mẩu chuyện, kiến thức và cảm hứng quà tặng đậm chất Huế — từ bàn trà, nhà rường đến những món quà mang đi.
            </p>
          </div>
          <Link href="/bai-viet" style={{ color: "#8a5a3a", textDecoration: "none", fontWeight: 600, border: "1px solid #d8cfc4", padding: "10px 14px", borderRadius: 4, background: "#fffdfa" }}>
            Xem tất cả bài viết →
          </Link>
        </div>

        {hasArticles ? (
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
        ) : (
          <StoryFallback />
        )}
      </div>
    </section>
  );
}
