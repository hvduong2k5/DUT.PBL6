"use client";

import Link from "next/link";
import { FormEvent, useEffect, useMemo, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { PublicApiError } from "@/lib/api-contract";
import type { CatalogResult, DiscoveryConfig, PricePreset, ProductSummary, ProductType } from "@/lib/catalog/types";
import { catalogSort } from "@/lib/catalog/query";
import { canonicalCategory } from "@/lib/catalog/categories";
import { catalogService } from "@/services/catalog-service";
import { ProductImage } from "@/components/product/product-image";
import { HeritageBanner, type BannerSlide } from "@/components/heritage/heritage-banner";

const VND = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });
const SORT_OPTIONS = [
  ["NEWEST", "Mới nhất"],
  ["PRICE_ASC", "Giá thấp đến cao"],
  ["PRICE_DESC", "Giá cao đến thấp"]
] as const;

function samePricePreset(params: URLSearchParams, preset: PricePreset): boolean {
  return (params.get("minPrice") ?? undefined) === (preset.minPrice?.toString() ?? undefined)
    && (params.get("maxPrice") ?? undefined) === (preset.maxPrice?.toString() ?? undefined);
}

type Rating = { count:number; average:number };
function useCatalogRatings(ids:string) {
  const [ratings,setRatings]=useState<Record<string,Rating>>({});
  useEffect(()=>{
    if(!ids)return;
    const controller=new AbortController();
    fetch("/api/reviews/ratings?ids="+encodeURIComponent(ids),{signal:controller.signal,cache:"no-store"})
      .then(r=>r.ok?r.json():null)
      .then(body=>{if(!controller.signal.aborted)setRatings(body?.ratings??{})})
      .catch(()=>{if(!controller.signal.aborted)setRatings({})});
    return ()=>controller.abort();
  },[ids]);
  return ratings;
}

function ProductCard({ product,rating }: { product: ProductSummary;rating?:Rating }) {
  const offer = product.matchedOffer;
  const unavailable = offer.availability === "UNAVAILABLE";
  const unknown = offer.availability === "UNKNOWN";
  return (
    <article className="product-card">
      <Link className="product-image" href={`/products/${product.slug}`} aria-label={`Xem chi tiết ${product.name}`}>
        <ProductImage src={product.imageUrl} alt={product.name} fill sizes="(max-width: 760px) 100vw, (max-width: 1100px) 50vw, 30vw" />
        <div className="product-badges">
          {product.ocopStars ? <span>OCOP {product.ocopStars} sao</span> : null}
          {product.badges.filter((badge) => badge !== "OCOP " + product.ocopStars + " sao").slice(0, 1).map((badge) => <span className="soft" key={badge}>{badge}</span>)}
        </div>
        {unavailable ? <span className="sold-out-badge">Tạm hết hàng</span> : null}
      </Link>
      <div className="product-card-content">
        <p className="product-category">{product.categoryName}</p>
        <h2><Link href={`/products/${product.slug}`}>{product.name}</Link></h2>
        {rating?.count ? <Link href={`/products/${product.slug}#danh-gia`} style={{color:"#90581e",fontSize:14,fontWeight:600}}>★ {rating.average.toFixed(1).replace(".",",")} · {rating.count} đánh giá</Link> : null}
        <p className="product-description">{product.shortDescription}</p>
        <div className="product-offer-row">
          <div><strong>{VND.format(offer.priceVnd)}</strong><span>{offer.label}</span></div>
          <span className={offer.availability === "AVAILABLE" ? "stock-status" : "stock-status unavailable"}>{offer.availability === "AVAILABLE" ? "Còn hàng" : unknown ? "Đang kiểm tra tồn kho" : "Hết hàng"}</span>
        </div>
        <Link className="product-detail-link" href={`/products/${product.slug}`}>Xem chi tiết &amp; chọn quy cách <span aria-hidden="true">→</span></Link>
      </div>
    </article>
  );
}

const CATALOG_SLIDES: BannerSlide[] = [
  { kicker: "Tinh tuyển di sản", title: "Khám phá thức quà xứ Huế", lead: "Tìm món quà vừa ý từ những hương vị được gìn giữ qua nhiều thế hệ.",
    image: { src: "/images/heritage/photos/sp-ke-trung-bay.jpg", alt: "Kệ trưng bày hộp quà Gói Huế" } },
  { kicker: "Mè xửng & Trà Huế", title: "Hương vị dẻo thơm, thanh dịu", lead: "Mè xửng mạch nha và trà cung đình, đóng gói chỉn chu để thưởng thức hằng ngày.",
    image: { src: "/images/heritage/photos/sp-me-xung-hop-qua.jpg", alt: "Túi mè xửng giòn, hộp quà và đĩa trà hoa bên đĩa mè xửng" },
    cta: { href: "/products?category=me-xung", label: "Xem mè xửng Huế" } },
  { kicker: "Quà biếu Cố đô", title: "Hộp quà trao gửi tấm lòng", lead: "Hộp Đoàn Viên ba khoang, sẵn sàng làm quà cho người thân và đối tác.",
    image: { src: "/images/heritage/photos/sp-hop-qua-doan-vien.jpg", alt: "Hộp quà Đoàn Viên Gói Huế mở nắp" },
    cta: { href: "/products?category=hop-qua", label: "Xem quà biếu" } }
];

export function CatalogFlow() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const query = new URLSearchParams(searchParams.toString());
  const categorySlug = query.get("category");
  if (categorySlug) query.set("category", canonicalCategory(categorySlug));
  const queryString = query.toString();
  const [keyword, setKeyword] = useState(searchParams.get("q") ?? "");
  const [searchError, setSearchError] = useState("");
  const [config, setConfig] = useState<DiscoveryConfig | null>(null);
  const [result, setResult] = useState<CatalogResult | null>(null);
  const ratings=useCatalogRatings(result?.items.map(item=>item.id).join(",")??"");
  const [configError, setConfigError] = useState("");
  const [catalogError, setCatalogError] = useState("");
  const [loadingConfig, setLoadingConfig] = useState(true);
  const [loadingCatalog, setLoadingCatalog] = useState(true);
  const [retryKey, setRetryKey] = useState(0);

  const params = useMemo(() => new URLSearchParams(queryString), [queryString]);
  const scenario = params.get("mockScenario") ?? undefined;

  useEffect(() => {
    const urlKeyword = params.get("q") ?? "";
    Promise.resolve().then(() => setKeyword(urlKeyword));
  }, [params]);

  useEffect(() => {
    let active = true;
    Promise.resolve().then(() => {
      if (!active) return Promise.reject(new Error("cancelled"));
      setLoadingConfig(true);
      setConfigError("");
      return catalogService.getConfig(scenario);
    })
      .then((payload) => { if (active) setConfig(payload); })
      .catch((error: unknown) => { if (active) setConfigError(error instanceof Error ? error.message : "Không thể tải bộ lọc."); })
      .finally(() => { if (active) setLoadingConfig(false); });
    return () => { active = false; };
  }, [scenario, retryKey]);

  useEffect(() => {
    let active = true;
    Promise.resolve().then(() => {
      if (!active) return Promise.reject(new Error("cancelled"));
      setLoadingCatalog(true);
      setCatalogError("");
      return catalogService.getProducts(new URLSearchParams(queryString));
    })
      .then((payload) => { if (active) setResult(payload); })
      .catch((error: unknown) => {
        if (!active) return;
        setCatalogError(error instanceof PublicApiError ? error.message : "Không thể tải danh mục sản phẩm.");
      })
      .finally(() => { if (active) setLoadingCatalog(false); });
    return () => { active = false; };
  }, [queryString, retryKey]);

  function navigate(mutator: (next: URLSearchParams) => void, resetPage = true) {
    const next = new URLSearchParams(queryString);
    mutator(next);
    if (resetPage) next.delete("page");
    const nextQuery = next.toString();
    router.push(nextQuery ? `${pathname}?${nextQuery}` : pathname, { scroll: false });
  }

  function submitSearch(event: FormEvent) {
    event.preventDefault();
    const normalized = keyword.trim().replace(/\s+/gu, " ");
    if (normalized.length < 2) {
      setSearchError("Vui lòng nhập ít nhất 2 ký tự để tìm kiếm.");
      return;
    }
    setSearchError("");
    navigate((next) => {
      next.set("q", normalized);
    });
  }

  function toggleWeight(weight: number) {
    navigate((next) => {
      const current = new Set((next.get("weights") ?? "").split(",").filter(Boolean).map(Number));
      if (current.has(weight)) current.delete(weight); else current.add(weight);
      const value = [...current].sort((a, b) => a - b).join(",");
      if (value) next.set("weights", value); else next.delete("weights");
    });
  }

  function setPrice(preset?: PricePreset) {
    navigate((next) => {
      next.delete("minPrice");
      next.delete("maxPrice");
      if (preset?.minPrice !== undefined) next.set("minPrice", String(preset.minPrice));
      if (preset?.maxPrice !== undefined) next.set("maxPrice", String(preset.maxPrice));
    });
  }

  function resetFilters(clearKeyword = false) {
    navigate((next) => {
      ["category", "productType", "minPrice", "maxPrice", "ocopStars", "weights", "inStock"].forEach((key) => next.delete(key));
      if (clearKeyword) {
        next.delete("q");
        next.delete("sort");
        setKeyword("");
      }
    });
  }

  const chips = useMemo(() => {
    if (!config) return [];
    const items: Array<{ key: string; label: string; clear: (next: URLSearchParams) => void }> = [];
    const category = config.categories.find((item) => item.slug === params.get("category"));
    const productType = config.productTypes.find((item) => item.value === params.get("productType"));
    const weights = (params.get("weights") ?? "").split(",").filter(Boolean).map(Number);
    const price = config.pricePresets.find((preset) => samePricePreset(params, preset));
    const ocopStars = params.get("ocopStars");
    if (params.get("q")) items.push({ key: "q", label: `“${params.get("q")}”`, clear: (next) => { next.delete("q"); next.delete("sort"); setKeyword(""); } });
    if (category) items.push({ key: "category", label: category.name, clear: (next) => next.delete("category") });
    if (productType) items.push({ key: "productType", label: productType.label, clear: (next) => next.delete("productType") });
    if (price) items.push({ key: "price", label: price.label, clear: (next) => { next.delete("minPrice"); next.delete("maxPrice"); } });
    if (ocopStars) items.push({ key: "ocopStars", label: `OCOP ${ocopStars} sao`, clear: (next) => next.delete("ocopStars") });
    weights.forEach((weight) => items.push({ key: `weight-${weight}`, label: `${weight}g`, clear: (next) => {
      const remaining = weights.filter((item) => item !== weight);
      if (remaining.length) next.set("weights", remaining.join(",")); else next.delete("weights");
    } }));
    if (params.get("inStock") === "true") items.push({ key: "inStock", label: "Chỉ sản phẩm còn hàng", clear: (next) => next.delete("inStock") });
    return items;
  }, [config, params]);

  const currentPage = Number(params.get("page") ?? 1);
  const pageSize = Number(params.get("pageSize") ?? 9);
  const totalPages = Math.max(1, result?.totalPages ?? 0);

  return (
    <main className="catalog-page">
      <div className="catalog-breadcrumbs"><Link href="/">Trang chủ</Link><span>/</span><strong>Khám phá sản phẩm</strong></div>
      <HeritageBanner className="gh-banner--compact" level={1} titleId="catalog-title" slides={CATALOG_SLIDES}>
        <form className="gh-trace-form" onSubmit={submitSearch} noValidate>
          <label className="gh-trace-form__label" htmlFor="catalog-keyword">Tìm trong kho thức quà</label>
          <div className="gh-trace-form__row"><input id="catalog-keyword" className="gh-field" value={keyword} onChange={(event) => { setKeyword(event.target.value); setSearchError(""); }} placeholder="Thử “mè xửng”, “hạt sen”, “trà”…" aria-invalid={Boolean(searchError)} /><button type="submit" className="gh-btn gh-btn--fold">Tìm kiếm</button></div>
          {searchError ? <small className="gh-trace-form__error" role="alert">{searchError}</small> : null}
        </form>
      </HeritageBanner>

      <div className="catalog-layout">
        <aside className="catalog-filters" aria-label="Bộ lọc sản phẩm">
          <div className="filter-title"><div><h2>Bộ lọc</h2></div><button type="button" onClick={() => resetFilters()}>Đặt lại</button></div>
          {loadingConfig ? <div className="filter-loading">Đang tải bộ lọc…</div> : null}
          {configError ? <div className="filter-error"><p>{configError}</p><button type="button" onClick={() => setRetryKey((value) => value + 1)}>Thử lại</button></div> : null}
          {config ? <>
            <fieldset><legend>Danh mục</legend><label className={!params.get("category") ? "selected" : ""}><input type="radio" name="category" checked={!params.get("category")} onChange={() => navigate((next) => next.delete("category"))} />Tất cả thức quà</label>{config.categories.map((category) => <label className={params.get("category") === category.slug ? "selected" : ""} key={category.slug}><input type="radio" name="category" checked={params.get("category") === category.slug} onChange={() => navigate((next) => next.set("category", category.slug))} />{category.name}</label>)}</fieldset>
            <fieldset><legend>Khoảng giá</legend><label className={!params.get("minPrice") && !params.get("maxPrice") ? "selected" : ""}><input type="radio" name="price" checked={!params.get("minPrice") && !params.get("maxPrice")} onChange={() => setPrice()} />Tất cả mức giá</label>{config.pricePresets.map((preset) => <label className={samePricePreset(params, preset) ? "selected" : ""} key={preset.label}><input type="radio" name="price" checked={samePricePreset(params, preset)} onChange={() => setPrice(preset)} />{preset.label}</label>)}</fieldset>
            <fieldset><legend>Chứng nhận OCOP</legend><label className={!params.get("ocopStars") ? "selected" : ""}><input type="radio" name="ocopStars" checked={!params.get("ocopStars")} onChange={() => navigate((next) => next.delete("ocopStars"))} />Tất cả hạng sao</label>{[5, 4, 3].map((stars) => <label className={params.get("ocopStars") === String(stars) ? "selected" : ""} key={stars}><input type="radio" name="ocopStars" checked={params.get("ocopStars") === String(stars)} onChange={() => navigate((next) => next.set("ocopStars", String(stars)))} />OCOP {stars} sao</label>)}</fieldset>
            {config.weightOptions.length ? <fieldset><legend>Khối lượng</legend><div className="weight-options">{config.weightOptions.map((weight) => { const checked = (params.get("weights") ?? "").split(",").includes(String(weight)); return <label className={checked ? "selected" : ""} key={weight}><input type="checkbox" checked={checked} onChange={() => toggleWeight(weight)} />{weight}g</label>; })}</div></fieldset> : null}
            {config.productTypes.length ? <fieldset><legend>Loại sản phẩm</legend>{config.productTypes.map((type) => <label className={params.get("productType") === type.value ? "selected" : ""} key={type.value}><input type="checkbox" checked={params.get("productType") === type.value} onChange={() => navigate((next) => { if (next.get("productType") === type.value) next.delete("productType"); else next.set("productType", type.value satisfies ProductType); })} />{type.label}</label>)}</fieldset> : null}
          </> : null}
        </aside>

        <section className="catalog-results" aria-live="polite" aria-busy={loadingCatalog}>
          <div className="results-toolbar">
            <div><span className="eyebrow">Bộ sưu tập Gói Huế</span><h2>{params.get("q") ? `Kết quả cho “${params.get("q")}”` : "Tất cả sản phẩm"}</h2><p>{loadingCatalog ? "Đang tìm thức quà phù hợp…" : `${result?.filteredCount ?? 0} sản phẩm phù hợp`}</p></div>
            <label>Sắp xếp<select value={catalogSort(params.get("sort"))} onChange={(event) => navigate((next) => next.set("sort", event.target.value))}>{SORT_OPTIONS.map(([value, label]) => <option value={value} key={value}>{label}</option>)}</select></label>
          </div>

          {chips.length ? <div className="filter-chips" aria-label="Bộ lọc đang dùng">{chips.map((chip) => <button key={chip.key} type="button" onClick={() => navigate(chip.clear)}>{chip.label}<span aria-hidden="true">×</span></button>)}<button className="clear-filters" type="button" onClick={() => resetFilters(true)}>Xóa tất cả</button></div> : null}

          {loadingCatalog ? <div className="catalog-loading"><span className="large-spinner" /><p>Đang tìm thức quà phù hợp…</p></div> : null}
          {!loadingCatalog && catalogError ? <div className="catalog-state error-state"><h2>Kho thức quà đang gián đoạn</h2><p>{catalogError}</p><button className="primary-button" type="button" onClick={() => setRetryKey((value) => value + 1)}>Thử tải lại</button></div> : null}
          {!loadingCatalog && !catalogError && result?.items.length === 0 ? <div className="catalog-state"><h2>Chưa tìm thấy thức quà phù hợp</h2><p>Hãy thử từ khóa rộng hơn hoặc bớt một vài bộ lọc.</p><button className="primary-button" type="button" onClick={() => resetFilters(true)}>Xem toàn bộ sản phẩm</button></div> : null}
          {!loadingCatalog && !catalogError && result?.items.length ? <div className="product-grid">{result.items.map((product) => <ProductCard product={product} rating={ratings[product.id]} key={product.id} />)}</div> : null}

          {!loadingCatalog && !catalogError && result && result.filteredCount > pageSize ? <nav className="catalog-pagination" aria-label="Phân trang sản phẩm"><button type="button" disabled={currentPage <= 1} onClick={() => navigate((next) => next.set("page", String(currentPage - 1)), false)}>← Trước</button><span>Trang <strong>{currentPage}</strong> / {totalPages}</span><button type="button" disabled={currentPage >= totalPages} onClick={() => navigate((next) => next.set("page", String(currentPage + 1)), false)}>Sau →</button></nav> : null}
        </section>
      </div>
    </main>
  );
}
