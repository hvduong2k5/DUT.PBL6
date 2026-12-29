"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { PublicApiError } from "@/lib/api-contract";
import { useEffect, useMemo, useState } from "react";
import { MAX_CART_ITEM_QUANTITY } from "@/lib/cart/validation";
import type { ProductDetail, ProductSku } from "@/lib/product-detail/types";
import { ProductImage } from "@/components/product/product-image";
import { useCartSummary } from "@/components/cart/cart-summary-provider";
import { cartService } from "@/services/cart-service";
import { productDetailService } from "@/services/product-detail-service";
import { MVP_FEATURE_GATES } from "@/lib/mvp-feature-gates";
import { useAuth } from "@/components/auth/auth-provider";
import { RecommendationRail } from "@/components/recommendation/recommendation-rail";
import { useRecommendation } from "@/components/recommendation/recommendation-provider";

const VND = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });

function formatPrice(product: ProductDetail, selectedSku?: ProductSku): string {
  if (selectedSku) return VND.format(selectedSku.priceVnd);
  const prices = product.skus.map((sku) => sku.priceVnd);
  if (!prices.length) return "Chưa công bố";
  const min = Math.min(...prices);
  const max = Math.max(...prices);
  return min === max ? VND.format(min) : `${VND.format(min)} – ${VND.format(max)}`;
}

function ProductDetailLoading() {
  return (
    <div className="detail-loading" aria-busy="true" aria-label="Đang tải chi tiết sản phẩm">
      <div className="detail-loading-gallery" />
      <div className="detail-loading-copy"><span /><span /><span /><span /></div>
    </div>
  );
}

export function ProductDetailFlow({ slug }: { slug: string }) {
  const { isEmployee, status } = useAuth();
  const recommendation = useRecommendation();
  const { record, consent } = recommendation;
  const { updateFromCart } = useCartSummary();
  const searchParams = useSearchParams();
  const scenario = searchParams.get("mockScenario") ?? undefined;
  const [product, setProduct] = useState<ProductDetail | null>(null);
  const [selectedSkuId, setSelectedSkuId] = useState<string>();
  const [activeImageUrl, setActiveImageUrl] = useState<string>();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<{ status?: number; message: string }>();
  const [selectionMessage, setSelectionMessage] = useState("");
  const [selectionErrorCode, setSelectionErrorCode] = useState("");
  const [quantity, setQuantity] = useState(1);
  const [addingToCart, setAddingToCart] = useState(false);
  const [addedToCart, setAddedToCart] = useState(false);
  const [retryKey, setRetryKey] = useState(0);

  useEffect(() => {
    let active = true;
    Promise.resolve().then(() => {
      if (!active) return Promise.reject(new Error("cancelled"));
      setLoading(true);
      setError(undefined);
      setProduct(null);
      setSelectedSkuId(undefined);
      setSelectionMessage("");
      setQuantity(1);
      setAddedToCart(false);
      return productDetailService.getBySlug(slug, scenario);
    }).then((payload) => {
      if (!active) return;
      setProduct(payload);
      setActiveImageUrl(payload.images[0]?.url);
      if (payload.skus.length === 1 && payload.skus[0].availability === "AVAILABLE") {
        setSelectedSkuId(payload.skus[0].skuId);
      }
    }).catch((cause: unknown) => {
      if (!active) return;
      if (cause instanceof PublicApiError) setError({ status: cause.status, message: cause.message });
      else setError({ message: "Không thể tải chi tiết sản phẩm lúc này." });
    }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, [retryKey, scenario, slug]);

  const selectedSku = useMemo(
    () => product?.skus.find((sku) => sku.skuId === selectedSkuId),
    [product, selectedSkuId]
  );
  const hasAvailableSku = product?.skus.some((sku) => sku.availability === "AVAILABLE") ?? false;
  const availableStock = selectedSku?.availableStock ?? null;
  const maxQuantity = availableStock !== null && availableStock > 0
    ? Math.min(availableStock, MAX_CART_ITEM_QUANTITY)
    : MAX_CART_ITEM_QUANTITY;
  const hasUnknownSku = product?.skus.some((sku) => sku.availability === "UNKNOWN") ?? false;

  useEffect(() => {
    if (selectedSkuId) record(selectedSkuId, "VIEW_ITEM");
  }, [selectedSkuId, record, consent?.consentVersion]);

  function selectSku(sku: ProductSku) {
    if (sku.availability !== "AVAILABLE") return;
    setSelectedSkuId(sku.skuId);
    if (sku.availableStock !== null && sku.availableStock !== undefined && sku.availableStock > 0) {
      setQuantity((value) => Math.min(Math.max(1, value), sku.availableStock!));
    }
    setSelectionMessage("");
    setAddedToCart(false);
    if (sku.imageUrl) setActiveImageUrl(sku.imageUrl);
  }

  async function addToCart() {
    if (!selectedSku) {
      setSelectionMessage("Vui lòng chọn một quy cách đang có thể mua trước khi tiếp tục.");
      return;
    }
    if (!Number.isInteger(quantity) || quantity < 1 || quantity > maxQuantity) {
      setSelectionMessage(availableStock !== null
        ? `Chỉ còn ${availableStock} sản phẩm cho quy cách này. Vui lòng chọn số lượng từ 1 đến ${maxQuantity}.`
        : `Số lượng phải là số nguyên từ 1 đến ${maxQuantity}.`);
      return;
    }
    setAddingToCart(true);
    setAddedToCart(false);
    setSelectionMessage("");
    setSelectionErrorCode("");
    try {
      const cart = await cartService.addItem({ skuId: selectedSku.skuId, quantity }, scenario);
      recommendation.record(selectedSku.skuId, "ADD_TO_CART");
      updateFromCart(cart);
      setAddedToCart(true);
      setSelectionMessage(`Đã thêm ${quantity} × ${selectedSku.label} vào giỏ. Giỏ hiện có ${cart.itemCount} sản phẩm.`);
    } catch (cause) {
      setSelectionMessage(cause instanceof PublicApiError ? cause.message : "Không thể thêm vào giỏ hàng lúc này.");
      setSelectionErrorCode(cause instanceof PublicApiError ? cause.code : "");
    } finally {
      setAddingToCart(false);
    }
  }

  if (loading) return <main className="product-detail-page"><ProductDetailLoading /></main>;

  if (error) {
    const notFound = error.status === 404;
    return (
      <main className="product-detail-page">
        <section className="detail-state" role="alert">
          <span className="gh-emblem" aria-hidden="true" />
          <p className="eyebrow">{notFound ? "Không tìm thấy" : "Kết nối gián đoạn"}</p>
          <h1>{notFound ? "Sản phẩm chưa sẵn sàng để xem" : "Chưa thể mở chi tiết sản phẩm"}</h1>
          <p>{notFound ? "Sản phẩm có thể không tồn tại hoặc chưa được phép công khai." : error.message}</p>
          <div>{!notFound ? <button className="primary-button" type="button" onClick={() => setRetryKey((value) => value + 1)}>Thử tải lại</button> : null}<Link href="/products">Trở về danh mục</Link></div>
        </section>
      </main>
    );
  }

  if (!product) return null;

  const activeImage = activeImageUrl ?? product.images[0]?.url;
  const foodInformation = product.foodInformation;
  return (
    <main className="product-detail-page" aria-live="polite">
      <nav className="detail-breadcrumbs" aria-label="Breadcrumb">
        <Link href="/">Trang chủ</Link><span aria-hidden="true">/</span>
        {product.category ? <><Link href={`/products?category=${product.category.slug}`}>{product.category.name}</Link><span aria-hidden="true">/</span></> : <><Link href="/products">Sản phẩm</Link><span aria-hidden="true">/</span></>}
        <strong>{product.name}</strong>
      </nav>

      <section className="detail-hero">
        <div className="product-gallery">
          <div className="gallery-main">
            {activeImage ? <ProductImage src={activeImage} alt={product.images.find((image) => image.url === activeImage)?.alt ?? product.name} fill priority loading="eager" sizes="(max-width: 860px) 100vw, 52vw" /> : <div className="gallery-empty">Chưa có ảnh sản phẩm</div>}
            {product.ocopCertification ? <span className="gallery-certification">{product.ocopCertification.label}</span> : null}
          </div>
          {activeImage?.includes("/images/catalog/v1/") ? <small>Ảnh minh họa · Quy cách theo thông tin sản phẩm</small> : null}
          {product.images.length > 1 ? <div className="gallery-thumbnails" aria-label="Ảnh sản phẩm">{product.images.map((image) => <button type="button" className={activeImage === image.url ? "active" : ""} aria-pressed={activeImage === image.url} onClick={() => setActiveImageUrl(image.url)} key={image.id}><ProductImage src={image.url} alt={image.alt} fill sizes="92px" /></button>)}</div> : null}
        </div>

        <div className="detail-purchase-panel">
          <p className="eyebrow">{product.category?.name ?? "Đặc sản Huế"}</p>
          <h1>{product.name}</h1>
          <p className="detail-lead">{product.shortDescription}</p>

          <div className="detail-price" aria-live="polite">
            <span>{selectedSku ? `Tạm tính cho ${quantity} sản phẩm` : product.skus.length === 1 ? "Giá bán" : "Khoảng giá theo quy cách"}</span>
            <strong>{selectedSku ? VND.format(selectedSku.priceVnd * quantity) : formatPrice(product)}</strong>
            <small>{selectedSku ? `Đơn giá ${VND.format(selectedSku.priceVnd)} · Chưa áp dụng khuyến mãi.` : "Giá bán Website, chưa áp dụng khuyến mãi."}</small>
          </div>

          <fieldset className="sku-picker" aria-describedby="sku-guidance sku-message">
            <legend>Quy cách sản phẩm</legend>
            <p id="sku-guidance">{product.skus.length > 1 ? "Chọn một quy cách để thêm vào giỏ hàng." : "Sản phẩm có một quy cách."}</p>
            <div>{product.skus.map((sku) => (
              <label className={`${selectedSkuId === sku.skuId ? "selected" : ""} ${sku.availability !== "AVAILABLE" ? "unavailable" : ""}`} key={sku.skuId}>
                <input type="radio" name="product-sku" value={sku.skuId} checked={selectedSkuId === sku.skuId} disabled={sku.availability !== "AVAILABLE"} onChange={() => selectSku(sku)} />
                <span className="sku-radio" aria-hidden="true" />
                <span className="sku-copy"><strong>{sku.label}</strong>{sku.flavor ? <small>{sku.flavor}</small> : null}<b>{VND.format(sku.priceVnd)}</b>{sku.availability !== "AVAILABLE" ? <em>{sku.unavailableReason || "Tạm thời không khả dụng"}</em> : sku.availableStock !== null && sku.availableStock !== undefined ? <em>Còn {sku.availableStock} sản phẩm</em> : null}</span>
              </label>
            ))}</div>
          </fieldset>

          <div className="selected-sku-summary">
            <span>Quy cách đang xác nhận</span>
            {selectedSku ? <dl><div><dt>Khối lượng</dt><dd>{selectedSku.weightGrams}g</dd></div><div><dt>Hương vị</dt><dd>{selectedSku.flavor || "Nguyên bản"}</dd></div><div><dt>Đóng gói</dt><dd>{selectedSku.packageType}</dd></div><div><dt>Khả dụng</dt><dd className="available">{availableStock !== null ? `Còn ${availableStock} sản phẩm` : "Có thể chọn"}</dd></div></dl> : <p>Chưa chọn SKU. Không có quy cách nào được ngầm xác nhận.</p>}
          </div>

          {isEmployee ? <div className="availability-banner employee-purchase-warning" role="note"><span aria-hidden="true">!</span><div><h2>Tài khoản nhân viên công vụ</h2><p>Chỉ được xem thông tin sản phẩm và quản trị; không thể tạo giỏ hàng hoặc đặt mua. Hãy đăng xuất và dùng tài khoản Customer cá nhân nếu cần mua hàng.</p><Link href="/admin">Đến Kênh Quản Trị →</Link></div></div> : status === "guest" && !MVP_FEATURE_GATES.guestOrder ? <a className="primary-link" href={`/login?returnUrl=${encodeURIComponent(`/products/${slug}`)}`}>Đăng nhập để mua hàng</a> : <><div className="detail-cart-actions">
            <label htmlFor="detail-quantity">Số lượng</label>
            <div className="detail-quantity-control">
              <button type="button" aria-label="Giảm số lượng" disabled={!selectedSku || addingToCart || quantity <= 1} onClick={() => setQuantity((value) => Math.max(1, value - 1))}>−</button>
              <input id="detail-quantity" type="number" min="1" max={maxQuantity} value={quantity} disabled={!selectedSku || addingToCart} onChange={(event) => setQuantity(Number(event.currentTarget.value))} />
              <button type="button" aria-label="Tăng số lượng" disabled={!selectedSku || addingToCart || quantity >= maxQuantity} onClick={() => setQuantity((value) => Math.min(maxQuantity, value + 1))}>+</button>
            </div>
            <button className="cart-integration-button" type="button" disabled={!hasAvailableSku || addingToCart} onClick={addToCart}>{!hasAvailableSku ? "Tạm thời không thể mua" : addingToCart ? "Đang thêm vào giỏ…" : selectedSku ? "Thêm vào giỏ hàng" : "Chọn SKU để tiếp tục"}</button>
            {selectedSku && availableStock !== null ? <small className="detail-stock-note">Còn {availableStock} sản phẩm</small> : null}
          </div>
          {selectionMessage ? <div id="sku-message" className={addedToCart ? "integration-note" : "selection-error"} role={addedToCart ? "status" : "alert"}><p>{selectionMessage}</p>{selectionErrorCode === "ACCOUNT_ACTIVATION_REQUIRED" ? <Link href="/account/profile">Hoàn thiện hồ sơ →</Link> : addedToCart ? <Link href="/cart">Xem giỏ hàng →</Link> : null}</div> : <p id="sku-message" className="integration-caption">Giỏ hàng không giữ tồn hoặc cố định giá; hệ thống sẽ kiểm tra lại khi mở cart.</p>}</>}
        </div>
      </section>

      {!hasAvailableSku ? <section className="availability-banner" role="status"><span className="gh-emblem" aria-hidden="true" /><div><h2>{hasUnknownSku ? "Tồn kho sản phẩm đang được đồng bộ" : "Sản phẩm đang tạm hết khả dụng"}</h2><p>{hasUnknownSku ? "Chưa thể thêm vào giỏ hàng cho đến khi cửa hàng xác nhận số lượng còn lại." : "Bạn vẫn có thể xem thông tin sản phẩm. Các SKU sẽ không thể chọn cho đến khi trạng thái bán được cập nhật."}</p></div></section> : null}

      <section className="product-story" aria-labelledby="product-story-title">
        <div><p className="eyebrow">Thông tin đã công bố</p><h2 id="product-story-title">Câu chuyện của thức quà</h2><p>{product.longDescription}</p></div>
        <aside>{product.category ? <><span>Phân loại</span><strong>{product.category.name}</strong></> : null}{product.productType ? <><span>Dòng sản phẩm</span><strong>{product.productType}</strong></> : null}{product.ocopCertification ? <><span>Chứng nhận</span><strong>{product.ocopCertification.label}</strong></> : null}</aside>
      </section>

      {foodInformation ? <section className="food-information" aria-labelledby="food-title">
        <div className="section-heading"><p className="eyebrow">Thông tin thực phẩm</p><h2 id="food-title">Hiểu rõ trước khi lựa chọn</h2><p>Dữ liệu catalog chung; ngày cụ thể của Batch/Lot không được hiển thị tại đây.</p></div>
        <div className="food-grid">
          <article><span className="gh-emblem" aria-hidden="true" /><h3>Thành phần</h3><p>{foodInformation.ingredients}</p>{foodInformation.allergenStatement ? <div className="allergen-note"><strong>Cảnh báo dị ứng</strong><p>{foodInformation.allergenStatement}</p></div> : null}</article>
          <article><span className="gh-emblem" aria-hidden="true" /><h3>Bảo quản</h3><p>{foodInformation.storageInstructions}</p></article>
          <article><span className="gh-emblem" aria-hidden="true" /><h3>Ngày sản xuất &amp; hạn dùng</h3><dl><dt>Ngày sản xuất</dt><dd>{foodInformation.manufacturingDatePolicy}</dd><dt>Hạn sử dụng catalog</dt><dd>{foodInformation.shelfLifeDescription}</dd></dl><small>Đây là chính sách shelf-life, không phải ngày của lô hàng sẽ giao.</small></article>
        </div>
      </section> : <section className="food-information" aria-labelledby="food-title"><div className="section-heading"><p className="eyebrow">Thông tin thực phẩm</p><h2 id="food-title">Thông tin đang được cập nhật</h2><p>Thông tin thành phần, cảnh báo dị ứng và hướng dẫn bảo quản đang được cập nhật. Vui lòng kiểm tra nhãn trên bao bì hoặc tra cứu lô hàng trước khi sử dụng.</p><Link className="product-detail-link" href="/#ocop-traceability">Tra cứu mã trên nhãn sản phẩm <span aria-hidden="true">→</span></Link></div></section>}

      {/* F-27: the reviews section is hidden until a reviews backend exists.
          No service owns reviews today, so ProductReviewsSection could only
          render its error state. The component is kept in the codebase for
          the future reviews build (F-27-build in the findings register). */}
      <RecommendationRail placement="product_detail" productId={product.id} skuCode={selectedSkuId} />
    </main>
  );
}
