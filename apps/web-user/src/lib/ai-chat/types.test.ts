import { describe, expect, it } from "vitest";
import { normalizeAiProductCard } from "./types";

describe("catalog advisor cards", () => {
  const card = { id: "abc", name: "Trà", sku: "OM-TR-01", stock: 80, price_vnd: 88000 };

  it("uses the Catalog detail path and storefront thumbnail", () => {
    const thumbnail = "https://pbl.npanhbao.dev/images/catalog/v1/tra-cung-dinh-g8.webp";
    expect(normalizeAiProductCard({ ...card, url: "/products/tra-g8", thumbnail_url: thumbnail }))
      .toMatchObject({ detailPath: "/products/tra-g8", thumbnail, priceVnd: 88000, stock: 80 });
  });

  it("does not accept external navigation or image URLs", () => {
    expect(normalizeAiProductCard({ ...card, url: "//example.com", thumbnail_url: "https://example.com/tea.webp" }))
      .toMatchObject({ detailPath: "/products/abc", thumbnail: null });
  });
});
