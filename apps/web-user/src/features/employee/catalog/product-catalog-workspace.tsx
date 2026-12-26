"use client";

import { FilePicker } from "@/components/file-picker";

import { SearchIcon } from "@/components/layout/icons";
import { useCallback, useEffect, useRef, useState } from "react";
import type { AdminCategory, AdminPriceRecord, AdminProductDetail, AdminProductImage, AdminProductList, AdminProductListParams, AdminProductSku, AdminProductSummary, ProductSaleStatus, ProductTransitionAction, SkuCreateInput, SkuPatchInput, StockProjectionPage } from "@/features/employee/catalog/types";
import { AdminCatalogApiError } from "@/features/employee/catalog/types";
import { adminCatalogService } from "@/features/employee/catalog/service";
import { adminMediaService } from "@/features/employee/media/service";

const DATE_TIME = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });
const MONEY = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });
const PAGE_SIZE = 20;
const SALES_CHANNELS = ["D2C_WEB", "MOBILE_APP", "B2B_WHOLESALE", "POS_QUAY", "SHOPEE", "TIKTOK"] as const;
const PACKAGING_TYPES: Array<{ value: string; label: string }> = [
  { value: "HOP_GIAY_KRAFT", label: "Hộp giấy kraft" },
  { value: "HOP_THIEC", label: "Hộp thiếc" },
  { value: "GOI_HUT_CHAN_KHONG", label: "Gói hút chân không" },
  { value: "HOP_QUA_TANG", label: "Hộp quà tặng" },
  { value: "DANG_ROI", label: "Dạng rời" }
];
type ProductListFilters = { q: string; status: "ALL" | ProductSaleStatus; category: string; foodState: string };
function errorMessage(cause: unknown, fallback: string): string {
  if (cause instanceof AdminCatalogApiError) return cause.message;
  if (cause instanceof Error && cause.message) return cause.message;
  return fallback;
}
function packagingEnumFromLabel(label: string | null | undefined): string {
  if (!label) return "";
  const normalized = label.trim().toLowerCase();
  const match = PACKAGING_TYPES.find((item) => item.value.toLowerCase() === normalized || item.value.toLowerCase().replace(/_/g, " ") === normalized || item.label.toLowerCase() === normalized);
  return match?.value ?? "";
}

function ProductThumb({ product, size = 52 }: { product: Pick<AdminProductSummary, "name" | "coverImageUrl" | "coverImageAlt">; size?: number }) {
  const [failed, setFailed] = useState(false);
  if (!product.coverImageUrl || failed) return <span aria-label={`Chưa có ảnh ${product.name}`} style={{ display: "inline-grid", placeItems: "center", width: size, height: size, borderRadius: 6, background: "#f1e7d7", color: "#8a6d4f", fontSize: 11, textAlign: "center" }}>Chưa có ảnh</span>;
  return <img src={product.coverImageUrl} alt={product.coverImageAlt || product.name} width={size} height={size} loading="lazy" onError={() => setFailed(true)} style={{ width: size, height: size, objectFit: "cover", borderRadius: 6 }} />;
}
function CategoryThumb({ category, size = 52 }: { category: Pick<AdminCategory, "name" | "imageUrl">; size?: number }) {
  const [failed, setFailed] = useState(false);
  if (!category.imageUrl || failed) return <span aria-label={`Chưa có ảnh ${category.name}`} style={{ display: "inline-grid", placeItems: "center", width: size, height: size, borderRadius: 6, background: "#f1e7d7", color: "#8a6d4f", fontSize: 11, textAlign: "center" }}>Chưa có ảnh</span>;
  return <img src={category.imageUrl} alt={`Ảnh danh mục ${category.name}`} width={size} height={size} loading="lazy" onError={() => setFailed(true)} style={{ width: size, height: size, objectFit: "cover", borderRadius: 6 }} />;
}
function ProductStatus({ product }: { product: Pick<AdminProductSummary, "saleStatus" | "saleStatusLabel"> }) { return <span className={`admin-status product-${product.saleStatus.toLowerCase()}`}>{product.saleStatusLabel}</span>; }
function Modal({ title, subtitle, onClose, children }: { title: string; subtitle?: string; onClose: () => void; children: React.ReactNode }) { return <div className="admin-modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}><section className="admin-modal wide" role="dialog" aria-modal="true" aria-label={title}><header><div><h2>{title}</h2>{subtitle ? <p>{subtitle}</p> : null}</div><button type="button" onClick={onClose} aria-label="Đóng popup">×</button></header>{children}</section></div>; }

export function ProductCatalogWorkspace() {
  const [data, setData] = useState<AdminProductList | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [status, setStatus] = useState<"ALL" | ProductSaleStatus>("ALL");
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("ALL");
  const [foodState, setFoodState] = useState("ALL");
  const [menuId, setMenuId] = useState("");
  const [selected, setSelected] = useState<AdminProductSummary | null>(null);
  const [detail, setDetail] = useState<AdminProductDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState("");
  const [notice, setNotice] = useState("");
  const [page, setPage] = useState(1);
  const [stockOpen, setStockOpen] = useState(false);
  const [productForm, setProductForm] = useState<AdminProductSummary | "new" | null>(null);
  const [categoriesOpen, setCategoriesOpen] = useState(false);
  const searchTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const load = useCallback(async (targetPage: number, filters: ProductListFilters) => {
    setLoading(true);
    setLoadError("");
    try {
      const params: AdminProductListParams = { page: targetPage, pageSize: PAGE_SIZE };
      if (filters.q.trim()) params.q = filters.q.trim();
      if (filters.status !== "ALL") params.status = filters.status;
      if (filters.category !== "ALL") params.categoryId = filters.category;
      if (filters.foodState === "COMPLETE") params.foodComplete = true;
      else if (filters.foodState === "INCOMPLETE") params.foodComplete = false;
      setData(await adminCatalogService.products(params));
      setPage(targetPage);
    } catch (cause) {
      setLoadError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải danh mục sản phẩm.");
    } finally {
      setLoading(false);
    }
  }, []);

  const currentFilters = (): ProductListFilters => ({ q: query, status, category, foodState });
  const reloadCurrent = () => load(page, currentFilters());

  useEffect(() => {
    void Promise.resolve().then(() => load(1, { q: "", status: "ALL", category: "ALL", foodState: "ALL" }));
    return () => { if (searchTimer.current) clearTimeout(searchTimer.current); };
  }, [load]);

  function handleStatus(next: "ALL" | ProductSaleStatus) {
    if (searchTimer.current) clearTimeout(searchTimer.current);
    setStatus(next);
    void load(1, { q: query, status: next, category, foodState });
  }
  function handleQuery(value: string) {
    setQuery(value);
    if (searchTimer.current) clearTimeout(searchTimer.current);
    searchTimer.current = setTimeout(() => { void load(1, { q: value, status, category, foodState }); }, 300);
  }
  function handleCategory(value: string) {
    if (searchTimer.current) clearTimeout(searchTimer.current);
    setCategory(value);
    void load(1, { q: query, status, category: value, foodState });
  }
  function handleFoodState(value: string) {
    if (searchTimer.current) clearTimeout(searchTimer.current);
    setFoodState(value);
    void load(1, { q: query, status, category, foodState: value });
  }
  function resetFilters() {
    if (searchTimer.current) clearTimeout(searchTimer.current);
    setQuery("");
    setCategory("ALL");
    setFoodState("ALL");
    setStatus("ALL");
    void load(1, { q: "", status: "ALL", category: "ALL", foodState: "ALL" });
  }

  async function openDetail(item: AdminProductSummary) { setMenuId(""); setSelected(item); setDetail(null); setDetailError(""); setDetailLoading(true); try { const result = await adminCatalogService.product(item.productId); setDetail({ ...result, ...item, foodInformation: item.foodInformationComplete ? result.foodInformation : null }); } catch (cause) { setDetailError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải chi tiết sản phẩm."); } finally { setDetailLoading(false); } }
  async function refreshDetail() {
    if (!selected) return;
    const result = await adminCatalogService.product(selected.productId);
    setDetail(result);
  }

  if (loading) return <div className="admin-page"><div className="admin-page-skeleton"><div /><div /><div /></div></div>;
  if (!data) return <div className="admin-page"><section className="admin-error-state"><span>!</span><h1>Chưa thể tải danh mục sản phẩm</h1><p>{loadError}</p><button className="admin-primary-button" onClick={() => void reloadCurrent()}>Thử lại</button></section></div>;

  const totalPages = Math.max(1, Math.ceil((data.total || data.items.length) / PAGE_SIZE));
  const statusTotal = data.statusCounts.filter((item) => item.status !== "ALL").reduce((sum, item) => sum + item.count, 0);
  const totalProducts = status === "ALL" ? (data.total || statusTotal) : (statusTotal || data.total);
  const goToPage = (nextPage: number) => {
    const clamped = Math.min(Math.max(1, nextPage), totalPages);
    if (clamped !== page) void load(clamped, currentFilters());
  };

  return <div className="admin-page"><header className="admin-page-header"><div><nav>Admin <span>›</span> Danh mục <span>›</span> Sản phẩm và biến thể</nav><h1>Quản lý Sản phẩm và biến thể</h1><p>Xem và cập nhật sản phẩm, biến thể, giá cơ bản, thông tin thực phẩm và trạng thái bán.</p></div><div className="admin-page-actions"><button className="admin-primary-button" type="button" onClick={() => setProductForm("new")}>Tạo sản phẩm</button><button className="admin-secondary-button" type="button" onClick={() => setCategoriesOpen(true)}>Danh mục</button><button className="admin-secondary-button" type="button" onClick={() => setStockOpen(true)}>Tồn kho SKU</button><button className="admin-secondary-button" type="button" onClick={() => void reloadCurrent()}>Làm mới</button></div></header>
    {notice ? <p className="admin-section-note">✓ {notice}</p> : null}<section className="admin-summary-grid"><article><span>Tổng sản phẩm</span><strong>{totalProducts}</strong><small>Trong danh mục hiện tại</small></article><article><span>Đang bán</span><strong>{data.statusCounts.find((item) => item.status === "ON_SALE")?.count ?? data.items.filter((item) => item.saleStatus === "ON_SALE").length}</strong><small>Vẫn phụ thuộc tồn kho và Batch hợp lệ</small></article><article><span>Tổng SKU</span><strong>{data.items.reduce((sum, item) => sum + item.skuCount, 0)}</strong><small>Trên trang hiện tại</small></article><article><span>Thiếu thông tin thực phẩm</span><strong>{data.items.filter((item) => !item.foodInformationComplete).length}</strong><small>Trên trang hiện tại</small></article></section>
    <section className="admin-list-card"><div className="admin-status-tabs" role="tablist" aria-label="Lọc theo trạng thái bán">{data.statusCounts.map((item) => <button className={status === item.status ? "active" : ""} type="button" role="tab" aria-selected={status === item.status} onClick={() => handleStatus(item.status)} key={item.status}>{item.label}<b>{item.count}</b></button>)}</div><div className="admin-list-toolbar"><label className="admin-table-search"><span aria-hidden="true"><SearchIcon /></span><input value={query} onChange={(event) => handleQuery(event.target.value)} placeholder="Tìm theo tên sản phẩm hoặc danh mục…" /></label><label><span className="sr-only">Danh mục</span><select value={category} onChange={(event) => handleCategory(event.target.value)}><option value="ALL">Tất cả danh mục</option>{data.categories.map((item) => <option value={item.categoryId} key={item.categoryId}>{item.categoryName}</option>)}</select></label><label><span className="sr-only">Thông tin thực phẩm</span><select value={foodState} onChange={(event) => handleFoodState(event.target.value)}><option value="ALL">Mọi trạng thái dữ liệu</option><option value="COMPLETE">Đủ thông tin thực phẩm</option><option value="INCOMPLETE">Thiếu thông tin thực phẩm</option></select></label><button className="admin-filter-reset" type="button" onClick={resetFilters}>Đặt lại</button></div><div className="admin-table-meta"><span>Hiển thị <strong>{data.items.length}</strong> sản phẩm</span><span>Tính lúc {DATE_TIME.format(new Date(data.calculatedAt))}</span></div>
      <div className="admin-table-wrap"><table className="admin-table admin-product-table"><thead><tr><th>Sản phẩm</th><th>Danh mục</th><th>Trạng thái bán</th><th>SKU</th><th>Giá cơ bản từ</th><th>Thông tin thực phẩm</th><th>Cập nhật</th><th aria-label="Tùy chọn" /></tr></thead><tbody>{data.items.map((item) => <tr key={item.productId}><td><span style={{ display: "flex", alignItems: "center", gap: 10 }}><ProductThumb product={item} /><strong>{item.name}</strong></span></td><td>{item.categoryName}</td><td><ProductStatus product={item} /></td><td><strong>{item.onSaleSkuCount}/{item.skuCount}</strong><small>SKU đang bán</small></td><td>{item.basePriceFromVnd === null ? "—" : MONEY.format(item.basePriceFromVnd)}</td><td><span className={`admin-data-state ${item.foodInformationComplete ? "complete" : "incomplete"}`}>{item.foodInformationComplete ? "Đầy đủ" : "Cần bổ sung"}</span></td><td>{DATE_TIME.format(new Date(item.updatedAt))}</td><td className="admin-action-cell"><button type="button" aria-label={`Tùy chọn ${item.name}`} onClick={() => setMenuId((current) => current === item.productId ? "" : item.productId)}>•••</button>{menuId === item.productId ? <div className="admin-row-menu"><button type="button" onClick={() => void openDetail(item)}>Xem chi tiết sản phẩm</button><button type="button" onClick={() => { setMenuId(""); setProductForm(item); }}>Sửa sản phẩm</button><button type="button" onClick={() => { setMenuId(""); if (window.confirm(`Lưu trữ (xóa mềm) sản phẩm ${item.name}?`)) void adminCatalogService.archiveProduct(item.productId, item.revision).then(async () => { setNotice(`Đã lưu trữ ${item.name}.`); await reloadCurrent(); }).catch((cause) => setNotice(cause instanceof AdminCatalogApiError ? cause.message : "Không thể lưu trữ sản phẩm.")); }}>Lưu trữ sản phẩm</button></div> : null}</td></tr>)}</tbody></table>{!data.items.length ? <div className="admin-empty"><h3>Không có sản phẩm phù hợp</h3><p>Hãy thay đổi trạng thái, từ khóa hoặc bộ lọc hiện tại.</p></div> : null}</div><footer className="admin-pagination"><span>Trang {page} / {totalPages} · Tổng {data.total}</span><div><button type="button" disabled={page <= 1} aria-label="Trang trước" onClick={() => goToPage(page - 1)}>‹</button><button className="active" type="button">{page}</button><button type="button" disabled={page >= totalPages} aria-label="Trang sau" onClick={() => goToPage(page + 1)}>›</button></div></footer></section>
    {productForm ? <ProductFormModal product={productForm === "new" ? null : productForm} categories={data.categories} onClose={() => setProductForm(null)} onDone={async (msg) => { setProductForm(null); setNotice(msg); await reloadCurrent(); }} /> : null}
    {categoriesOpen ? <CategoriesModal onClose={() => setCategoriesOpen(false)} onChanged={() => void reloadCurrent()} /> : null}
    {stockOpen ? <StockModal onClose={() => setStockOpen(false)} /> : null}
    {selected ? <Modal title={selected.name} subtitle="Chi tiết sản phẩm" onClose={() => setSelected(null)}>{detailLoading ? <div className="admin-modal-loading">Đang tải thông tin sản phẩm…</div> : detail ? <><ProductDetailContent detail={detail} onReloadDetail={refreshDetail} onReloadList={reloadCurrent} onNotice={setNotice} /><details className="staff-references"><summary>Mã sản phẩm</summary>{selected.productId}</details></> : <div className="admin-inline-error">{detailError}</div>}</Modal> : null}
  </div>;
}

function ProductDetailContent({ detail, onReloadDetail, onReloadList, onNotice }: { detail: AdminProductDetail; onReloadDetail: () => Promise<void>; onReloadList: () => Promise<void>; onNotice: (msg: string) => void }) {
  const [createSkuOpen, setCreateSkuOpen] = useState(false);
  const [patchSkuTarget, setPatchSkuTarget] = useState<AdminProductSku | null>(null);
  const [priceSkuTarget, setPriceSkuTarget] = useState<AdminProductSku | null>(null);
  const [patchImageTarget, setPatchImageTarget] = useState<AdminProductImage | null>(null);
  const [reviewImageTarget, setReviewImageTarget] = useState<{ image: AdminProductImage; decision: "APPROVED" | "REJECTED" } | null>(null);
  const [addImageOpen, setAddImageOpen] = useState(false);
  const [actionError, setActionError] = useState("");
  const [busyAction, setBusyAction] = useState("");

  async function reloadAll(msg?: string) {
    if (msg) onNotice(msg);
    await onReloadDetail();
    await onReloadList();
  }
  async function handleTransition(action: ProductTransitionAction, label: string) {
    if (!window.confirm(`${label} sản phẩm ${detail.name}?`)) return;
    setActionError("");
    setBusyAction(action);
    try {
      await adminCatalogService.transitionProduct(detail.productId, action, detail.revision);
      await reloadAll(`Đã thực hiện: ${label}.`);
    } catch (cause) {
      const msg = errorMessage(cause, "Không thể chuyển trạng thái sản phẩm.");
      setActionError(msg);
      onNotice(msg);
    } finally {
      setBusyAction("");
    }
  }
  async function handleDeleteImage(image: AdminProductImage) {
    if (!window.confirm(`Xóa ảnh "${image.altText || image.imageId}" khỏi sản phẩm?`)) return;
    setActionError("");
    try {
      await adminCatalogService.deleteProductImage(detail.productId, image.imageId);
      await reloadAll("Đã xóa ảnh sản phẩm.");
    } catch (cause) {
      const msg = errorMessage(cause, "Không thể xóa ảnh sản phẩm.");
      setActionError(msg);
      onNotice(msg);
    }
  }
  const transitions: Array<{ action: ProductTransitionAction; label: string }> = [
    { action: "SUBMIT_FOR_REVIEW", label: "Gửi duyệt" },
    { action: "APPROVE", label: "Duyệt" },
    { action: "REJECT", label: "Từ chối" },
    { action: "SUSPEND", label: "Tạm dừng" },
    { action: "ARCHIVE", label: "Lưu trữ" }
  ];

  return (
    <div className="admin-product-detail">
      <div className="admin-detail-summary">
        <ProductStatus product={detail} />
        <span>{detail.categoryName}</span>
        <span>Phiên bản {detail.revision}</span>
        {detail.approvalStatus ? <span>Phê duyệt: {detail.approvalStatus}</span> : null}
        {detail.listingStatus ? <span>Niên yết: {detail.listingStatus}</span> : null}
      </div>
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
        {transitions.map((item) => (
          <button key={item.action} className="admin-secondary-button" type="button" disabled={Boolean(busyAction)} onClick={() => void handleTransition(item.action, item.label)}>{item.label}</button>
        ))}
      </div>
      {actionError ? <div className="admin-inline-error">{actionError}</div> : null}
      <div className="admin-detail-grid">
        <section>
          <h3>Thông tin sản phẩm</h3>
          <dl>
            <div><dt>Tên sản phẩm</dt><dd>{detail.name}</dd></div>
            <div><dt>Mô tả ngắn</dt><dd>{detail.shortDescription}</dd></div>
            <div><dt>Mô tả đầy đủ</dt><dd>{detail.longDescription}</dd></div>
            <div><dt>Ảnh đại diện</dt><dd><ProductThumb product={detail} size={120} /></dd></div>
          </dl>
        </section>
        <section>
          <h3>Thông tin thực phẩm</h3>
          {detail.foodInformation ? (
            <dl>
              <div><dt>Thành phần</dt><dd>{detail.foodInformation.ingredients}</dd></div>
              <div><dt>Dị ứng</dt><dd>{detail.foodInformation.allergenStatement || "Không khai báo"}</dd></div>
              <div><dt>Bảo quản</dt><dd>{detail.foodInformation.storageInstructions}</dd></div>
              <div><dt>Ngày sản xuất</dt><dd>{detail.foodInformation.manufacturingDatePolicy}</dd></div>
              <div><dt>Hạn sử dụng</dt><dd>{detail.foodInformation.shelfLifeDescription}</dd></div>
            </dl>
          ) : <div className="admin-inline-error">Thông tin thực phẩm chưa đầy đủ.</div>}
        </section>
      </div>
      <section>
        <header className="admin-section-heading">
          <div><h3>Ảnh sản phẩm</h3><p>Trạng thái duyệt và quét an toàn của từng ảnh.</p></div>
          <button className="admin-primary-button" type="button" onClick={() => setAddImageOpen(true)}>Thêm ảnh</button>
        </header>
        {detail.images.length ? (
          <div className="admin-table-wrap">
            <table className="admin-table">
              <thead><tr><th>Ảnh</th><th>Vai trò</th><th>Vị trí</th><th>Trạng thái duyệt</th><th>Quét an toàn</th><th>Tùy chọn</th></tr></thead>
              <tbody>
                {detail.images.map((image) => (
                  <tr key={image.imageId}>
                    <td>{image.url ? <img src={image.url} alt={image.altText || detail.name} width={64} height={48} loading="lazy" style={{ objectFit: "cover", borderRadius: 6 }} /> : "—"}<small>{image.altText}</small></td>
                    <td>{image.role}</td>
                    <td>{image.position}</td>
                    <td><span className="admin-status">{image.mediaStatus || "—"}</span></td>
                    <td><span className="admin-status">{image.scanStatus || "—"}</span></td>
                    <td>
                      <button className="admin-secondary-button" type="button" onClick={() => setPatchImageTarget(image)}>Sửa</button>{" "}
                      <button className="admin-secondary-button" type="button" onClick={() => void handleDeleteImage(image)}>Xóa</button>
                      {image.mediaStatus === "PENDING_REVIEW" ? <>{" "}<button className="admin-secondary-button" type="button" onClick={() => setReviewImageTarget({ image, decision: "APPROVED" })}>Duyệt</button>{" "}<button className="admin-secondary-button" type="button" onClick={() => setReviewImageTarget({ image, decision: "REJECTED" })}>Từ chối</button></> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : <p>Chưa có ảnh nào cho sản phẩm.</p>}
      </section>
      <section>
        <header className="admin-section-heading">
          <div><h3>Biến thể sản phẩm</h3><p>Giá, khối lượng và quy cách được quản lý độc lập theo SKU.</p></div>
          <div><strong>{detail.skus.length} SKU</strong>{" "}<button className="admin-primary-button" type="button" onClick={() => setCreateSkuOpen(true)}>Thêm biến thể</button></div>
        </header>
        <div className="admin-table-wrap">
          <table className="admin-permission-table admin-sku-table">
            <thead><tr><th>SKU</th><th>Mã tồn kho</th><th>Thuộc tính</th><th>Quy cách</th><th>Giá cơ bản</th><th>Trạng thái bán</th><th>Cập nhật</th><th>Tùy chọn</th></tr></thead>
            <tbody>
              {detail.skus.map((sku) => (
                <tr key={sku.skuId}>
                  <td><strong>{sku.label}</strong><small>{sku.skuCode}</small></td>
                  <td>{sku.inventorySkuCode || "—"}</td>
                  <td>{sku.weightGrams ? `${sku.weightGrams} g` : "—"}{sku.flavor ? ` · ${sku.flavor}` : ""}</td>
                  <td>{sku.packageType}</td>
                  <td>{MONEY.format(sku.basePriceVnd)}</td>
                  <td><span className={`admin-status product-${sku.saleStatus.toLowerCase()}`}>{sku.saleStatusLabel}</span></td>
                  <td>{DATE_TIME.format(new Date(sku.updatedAt))}</td>
                  <td>
                    <button className="admin-secondary-button" type="button" onClick={() => setPatchSkuTarget(sku)}>Sửa</button>{" "}
                    <button className="admin-secondary-button" type="button" onClick={() => setPriceSkuTarget(sku)}>Giá</button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <footer>Giá trên đây là giá cơ bản của SKU. Tồn kho, lô hàng và hạn sử dụng thực tế được quản lý ở phần tồn kho.</footer>
      {createSkuOpen ? <SkuCreateModal productId={detail.productId} onClose={() => setCreateSkuOpen(false)} onDone={async (msg) => { setCreateSkuOpen(false); await reloadAll(msg); }} /> : null}
      {patchSkuTarget ? <SkuPatchModal productId={detail.productId} sku={patchSkuTarget} onClose={() => setPatchSkuTarget(null)} onDone={async (msg) => { setPatchSkuTarget(null); await reloadAll(msg); }} /> : null}
      {priceSkuTarget ? <SkuPriceModal productId={detail.productId} sku={priceSkuTarget} onClose={() => setPriceSkuTarget(null)} onDone={async (msg) => { onNotice(msg); await onReloadDetail(); await onReloadList(); }} /> : null}
      {patchImageTarget ? <ProductImagePatchModal productId={detail.productId} image={patchImageTarget} onClose={() => setPatchImageTarget(null)} onDone={async (msg) => { setPatchImageTarget(null); await reloadAll(msg); }} /> : null}
      {reviewImageTarget ? <ProductImageReviewModal productId={detail.productId} image={reviewImageTarget.image} decision={reviewImageTarget.decision} onClose={() => setReviewImageTarget(null)} onDone={async (msg) => { setReviewImageTarget(null); await reloadAll(msg); }} /> : null}
      {addImageOpen ? <AddProductImageModal productId={detail.productId} onClose={() => setAddImageOpen(false)} onDone={async (msg) => { setAddImageOpen(false); await reloadAll(msg); }} /> : null}
    </div>
  );
}

function SkuCreateModal({ productId, onClose, onDone }: { productId: string; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [skuCode, setSkuCode] = useState("");
  const [variantName, setVariantName] = useState("");
  const [inventorySkuCode, setInventorySkuCode] = useState("");
  const [weightValue, setWeightValue] = useState("");
  const [weightUnit, setWeightUnit] = useState<"GRAM" | "KILOGRAM">("GRAM");
  const [flavor, setFlavor] = useState("");
  const [packagingType, setPackagingType] = useState(PACKAGING_TYPES[0].value);
  const [shelfLifeDays, setShelfLifeDays] = useState("");
  const [basePriceUnits, setBasePriceUnits] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const weight = Number(weightValue);
      const price = Number(basePriceUnits);
      if (!skuCode.trim() || !variantName.trim()) throw new Error("Vui lòng nhập mã SKU và tên biến thể.");
      if (!Number.isFinite(weight) || weight <= 0) throw new Error("Khối lượng phải lớn hơn 0.");
      if (!Number.isFinite(price) || price <= 0) throw new Error("Giá cơ bản phải lớn hơn 0.");
      const input: SkuCreateInput = {
        skuCode: skuCode.trim(),
        variantName: variantName.trim(),
        weightValue: weight,
        weightUnit,
        packagingType,
        basePriceUnits: Math.round(price)
      };
      if (inventorySkuCode.trim()) input.inventorySkuCode = inventorySkuCode.trim();
      if (flavor.trim()) input.flavor = flavor.trim();
      if (shelfLifeDays.trim()) input.shelfLifeDays = Number(shelfLifeDays);
      await adminCatalogService.addSku(productId, input);
      await onDone(`Đã thêm biến thể ${variantName.trim()}.`);
    } catch (cause) {
      setError(errorMessage(cause, "Không thể thêm biến thể."));
      setBusy(false);
    }
  }

  return (
    <Modal title="Thêm biến thể" subtitle="Tạo SKU mới cho sản phẩm" onClose={onClose}>
      <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
        <label><span>Mã SKU *</span><input value={skuCode} onChange={(e) => setSkuCode(e.target.value)} required /></label>
        <label><span>Tên biến thể *</span><input value={variantName} onChange={(e) => setVariantName(e.target.value)} required /></label>
        <label><span>Mã SKU tồn kho</span><input value={inventorySkuCode} onChange={(e) => setInventorySkuCode(e.target.value)} placeholder="Tùy chọn" /></label>
        <label><span>Khối lượng *</span><input type="number" min="0" step="any" value={weightValue} onChange={(e) => setWeightValue(e.target.value)} required /></label>
        <label><span>Đơn vị khối lượng</span><select value={weightUnit} onChange={(e) => setWeightUnit(e.target.value === "KILOGRAM" ? "KILOGRAM" : "GRAM")}><option value="GRAM">Gam</option><option value="KILOGRAM">Kilôgam</option></select></label>
        <label><span>Hương vị</span><input value={flavor} onChange={(e) => setFlavor(e.target.value)} /></label>
        <label><span>Loại bao bì *</span><select value={packagingType} onChange={(e) => setPackagingType(e.target.value)} required>{PACKAGING_TYPES.map((item) => <option value={item.value} key={item.value}>{item.label}</option>)}</select></label>
        <label><span>Hạn sử dụng (ngày)</span><input type="number" min="1" value={shelfLifeDays} onChange={(e) => setShelfLifeDays(e.target.value)} placeholder="Tùy chọn" /></label>
        <label><span>Giá cơ bản (VNĐ) *</span><input type="number" min="1" value={basePriceUnits} onChange={(e) => setBasePriceUnits(e.target.value)} required /></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang lưu…" : "Thêm biến thể"}</button></footer>
      </form>
    </Modal>
  );
}

function SkuPatchModal({ productId, sku, onClose, onDone }: { productId: string; sku: AdminProductSku; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [variantName, setVariantName] = useState(sku.label ?? "");
  const [inventorySkuCode, setInventorySkuCode] = useState(sku.inventorySkuCode ?? "");
  const [weightValue, setWeightValue] = useState(sku.weightGrams ? String(sku.weightGrams) : "");
  const [weightUnit, setWeightUnit] = useState<"GRAM" | "KILOGRAM">("GRAM");
  const [flavor, setFlavor] = useState(sku.flavor ?? "");
  const [packagingType, setPackagingType] = useState(packagingEnumFromLabel(sku.packageType));
  const [shelfLifeDays, setShelfLifeDays] = useState("");
  const [saleStatus, setSaleStatus] = useState(sku.saleStatus);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    adminCatalogService.getSku(productId, sku.skuId).then((variant) => {
      if (!alive) return;
      if (variant.name) setVariantName(variant.name);
      if (variant.weightValue !== null && variant.weightValue !== undefined) setWeightValue(String(variant.weightValue));
      if (variant.weightUnit) setWeightUnit(variant.weightUnit === "KILOGRAM" ? "KILOGRAM" : "GRAM");
      if (variant.flavor) setFlavor(variant.flavor);
      if (variant.packagingType) setPackagingType(variant.packagingType);
      if (variant.shelfLifeDays !== null && variant.shelfLifeDays !== undefined) setShelfLifeDays(String(variant.shelfLifeDays));
    }).catch(() => undefined);
    return () => { alive = false; };
  }, [productId, sku.skuId]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const input: SkuPatchInput = { expectedVersion: sku.revision, inventorySkuCode: inventorySkuCode.trim(), flavor: flavor.trim(), saleStatus };
      if (variantName.trim()) input.variantName = variantName.trim();
      if (weightValue.trim()) {
        const weight = Number(weightValue);
        if (!Number.isFinite(weight) || weight <= 0) throw new Error("Khối lượng phải lớn hơn 0.");
        input.weightValue = weight;
        input.weightUnit = weightUnit;
      }
      if (packagingType) input.packagingType = packagingType;
      if (shelfLifeDays.trim()) input.shelfLifeDays = Number(shelfLifeDays);
      await adminCatalogService.patchSku(productId, sku.skuId, input);
      await onDone(`Đã cập nhật biến thể ${sku.skuCode}.`);
    } catch (cause) {
      setError(errorMessage(cause, "Không thể cập nhật biến thể."));
      setBusy(false);
    }
  }

  return (
    <Modal title={`Sửa biến thể · ${sku.skuCode}`} subtitle="Cập nhật thông tin biến thể" onClose={onClose}>
      <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
        <label><span>Tên biến thể</span><input value={variantName} onChange={(e) => setVariantName(e.target.value)} /></label>
        <label><span>Mã SKU tồn kho</span><input value={inventorySkuCode} onChange={(e) => setInventorySkuCode(e.target.value)} placeholder="Để trống để xóa liên kết" /></label>
        <label><span>Khối lượng</span><input type="number" min="0" step="any" value={weightValue} onChange={(e) => setWeightValue(e.target.value)} /></label>
        <label><span>Đơn vị khối lượng</span><select value={weightUnit} onChange={(e) => setWeightUnit(e.target.value === "KILOGRAM" ? "KILOGRAM" : "GRAM")}><option value="GRAM">Gam</option><option value="KILOGRAM">Kilôgam</option></select></label>
        <label><span>Hương vị</span><input value={flavor} onChange={(e) => setFlavor(e.target.value)} /></label>
        <label><span>Loại bao bì</span><select value={packagingType} onChange={(e) => setPackagingType(e.target.value)}><option value="">Giữ nguyên</option>{PACKAGING_TYPES.map((item) => <option value={item.value} key={item.value}>{item.label}</option>)}</select></label>
        <label><span>Hạn sử dụng (ngày)</span><input type="number" min="1" value={shelfLifeDays} onChange={(e) => setShelfLifeDays(e.target.value)} placeholder="Tùy chọn" /></label>
        <label><span>Trạng thái bán</span><select value={saleStatus} onChange={(e) => setSaleStatus(e.target.value as AdminProductSku["saleStatus"])}><option value="ON_SALE">Đang bán</option><option value="PAUSED">Tạm dừng</option><option value="DISCONTINUED">Ngừng bán</option></select></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang lưu…" : "Lưu biến thể"}</button></footer>
      </form>
    </Modal>
  );
}

function SkuPriceModal({ productId, sku, onClose, onDone }: { productId: string; sku: AdminProductSku; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [prices, setPrices] = useState<AdminPriceRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [putChannel, setPutChannel] = useState<string>("D2C_WEB");
  const [putAmount, setPutAmount] = useState("");
  const [scheduleChannel, setScheduleChannel] = useState<string>("D2C_WEB");
  const [scheduleAmount, setScheduleAmount] = useState("");
  const [scheduleFrom, setScheduleFrom] = useState("");
  const [scheduleTo, setScheduleTo] = useState("");
  const [nowMs, setNowMs] = useState<number | null>(null);

  const loadPrices = useCallback(async () => {
    try {
      setPrices(await adminCatalogService.listPrices(productId, sku.skuId));
      setNowMs(Date.now());
    } catch (cause) {
      setError(errorMessage(cause, "Không thể tải bảng giá."));
    }
  }, [productId, sku.skuId]);

  useEffect(() => {
    let alive = true;
    void Promise.resolve().then(loadPrices).finally(() => { if (alive) setLoading(false); });
    return () => { alive = false; };
  }, [loadPrices]);

  async function handlePut(event: React.FormEvent) {
    event.preventDefault();
    const amount = Number(putAmount);
    if (!Number.isFinite(amount) || amount < 0) { setError("Vui lòng nhập giá hợp lệ."); return; }
    setBusy(true);
    setError("");
    try {
      await adminCatalogService.updatePrices(productId, sku.skuId, { expectedVariantVersion: sku.revision, prices: [{ channel: putChannel, amountUnits: Math.round(amount), currencyCode: "VND" }] });
      await loadPrices();
      await onDone("Đã cập nhật giá.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể cập nhật giá."));
    } finally {
      setBusy(false);
    }
  }

  async function handleSchedule(event: React.FormEvent) {
    event.preventDefault();
    const amount = Number(scheduleAmount);
    if (!Number.isFinite(amount) || amount < 0) { setError("Vui lòng nhập giá hợp lệ."); return; }
    if (!scheduleFrom) { setError("Vui lòng chọn thời điểm bắt đầu hiệu lực."); return; }
    setBusy(true);
    setError("");
    try {
      await adminCatalogService.schedulePrice(productId, sku.skuId, {
        channel: scheduleChannel,
        amountUnits: Math.round(amount),
        currencyCode: "VND",
        effectiveFrom: new Date(scheduleFrom).toISOString(),
        ...(scheduleTo ? { effectiveTo: new Date(scheduleTo).toISOString() } : {})
      });
      await loadPrices();
      await onDone("Đã lên lịch giá.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể lên lịch giá."));
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete(record: AdminPriceRecord) {
    if (!window.confirm("Hủy bản ghi giá đã lên lịch này?")) return;
    setError("");
    try {
      await adminCatalogService.deleteScheduledPrice(productId, sku.skuId, record.priceId);
      await loadPrices();
      await onDone("Đã hủy bản ghi giá.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể hủy bản ghi giá."));
    }
  }

  return (
    <Modal title={`Bảng giá · ${sku.skuCode}`} subtitle="Giá theo kênh bán của biến thể" onClose={onClose}>
      <div className="admin-action-form">
        {error ? <div className="admin-inline-error">{error}</div> : null}
        {loading ? <div className="admin-modal-loading">Đang tải bảng giá…</div> : (
          <div className="admin-table-wrap">
            <table className="admin-table">
              <thead><tr><th>Kênh</th><th>Giá</th><th>Trạng thái</th><th>Hiệu lực từ</th><th>Hiệu lực đến</th><th>Tùy chọn</th></tr></thead>
              <tbody>
                {prices.map((record) => (
                  <tr key={record.priceId}>
                    <td>{record.channel}</td>
                    <td>{MONEY.format(Math.max(0, record.amountUnits))}</td>
                    <td>{record.status}</td>
                    <td>{record.effectiveFrom ? DATE_TIME.format(new Date(record.effectiveFrom)) : "—"}</td>
                    <td>{record.effectiveTo ? DATE_TIME.format(new Date(record.effectiveTo)) : "—"}</td>
                    <td>{record.effectiveFrom && nowMs !== null && new Date(record.effectiveFrom).getTime() > nowMs ? <button className="admin-secondary-button" type="button" disabled={busy} onClick={() => void handleDelete(record)}>Hủy lịch</button> : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!prices.length ? <div className="admin-empty"><h3>Chưa có bản ghi giá</h3><p>Hãy cập nhật giá hoặc lên lịch giá mới bên dưới.</p></div> : null}
          </div>
        )}
        <form onSubmit={(e) => void handlePut(e)} style={{ display: "grid", gap: 16 }}>
          <h3>Cập nhật giá ngay</h3>
          <label><span>Kênh bán</span><select value={putChannel} onChange={(e) => setPutChannel(e.target.value)}>{SALES_CHANNELS.map((channel) => <option value={channel} key={channel}>{channel}</option>)}</select></label>
          <label><span>Giá (VNĐ) *</span><input type="number" min="0" value={putAmount} onChange={(e) => setPutAmount(e.target.value)} required /></label>
          <footer><button className="admin-primary-button" type="submit" disabled={busy}>Cập nhật giá</button></footer>
        </form>
        <form onSubmit={(e) => void handleSchedule(e)} style={{ display: "grid", gap: 16 }}>
          <h3>Lên lịch giá</h3>
          <label><span>Kênh bán</span><select value={scheduleChannel} onChange={(e) => setScheduleChannel(e.target.value)}>{SALES_CHANNELS.map((channel) => <option value={channel} key={channel}>{channel}</option>)}</select></label>
          <label><span>Giá (VNĐ) *</span><input type="number" min="0" value={scheduleAmount} onChange={(e) => setScheduleAmount(e.target.value)} required /></label>
          <label><span>Hiệu lực từ *</span><input type="datetime-local" value={scheduleFrom} onChange={(e) => setScheduleFrom(e.target.value)} required /></label>
          <label><span>Hiệu lực đến</span><input type="datetime-local" value={scheduleTo} onChange={(e) => setScheduleTo(e.target.value)} /></label>
          <footer><button className="admin-secondary-button" type="submit" disabled={busy}>Lên lịch giá</button></footer>
        </form>
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Đóng</button></footer>
      </div>
    </Modal>
  );
}

function ProductImagePatchModal({ productId, image, onClose, onDone }: { productId: string; image: AdminProductImage; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [altText, setAltText] = useState(image.altText ?? "");
  const [role, setRole] = useState(image.role || "GALLERY");
  const [position, setPosition] = useState(String(image.position ?? 0));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await adminCatalogService.patchProductImage(productId, image.imageId, { altText: altText.trim(), role, position: Number(position) || 0, expectedVersion: image.revision });
      await onDone("Đã cập nhật ảnh sản phẩm.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể cập nhật ảnh sản phẩm."));
      setBusy(false);
    }
  }

  return (
    <Modal title="Sửa ảnh sản phẩm" subtitle="Cập nhật mô tả, vai trò và vị trí ảnh" onClose={onClose}>
      <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
        <label><span>Mô tả ảnh</span><input value={altText} onChange={(e) => setAltText(e.target.value)} /></label>
        <label><span>Vai trò</span><select value={role} onChange={(e) => setRole(e.target.value)}><option value="COVER">Ảnh bìa</option><option value="GALLERY">Thư viện</option><option value="THUMBNAIL">Ảnh thu nhỏ</option></select></label>
        <label><span>Vị trí hiển thị</span><input type="number" min="0" value={position} onChange={(e) => setPosition(e.target.value)} /></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang lưu…" : "Lưu ảnh"}</button></footer>
      </form>
    </Modal>
  );
}

function ProductImageReviewModal({ productId, image, decision, onClose, onDone }: { productId: string; image: AdminProductImage; decision: "APPROVED" | "REJECTED"; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await adminCatalogService.reviewProductImage(productId, image.imageId, { decision, reason: reason.trim() || undefined, expectedVersion: image.revision });
      await onDone(decision === "APPROVED" ? "Đã duyệt ảnh sản phẩm." : "Đã từ chối ảnh sản phẩm.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể kiểm duyệt ảnh sản phẩm."));
      setBusy(false);
    }
  }

  return (
    <Modal title={decision === "APPROVED" ? "Duyệt ảnh sản phẩm" : "Từ chối ảnh sản phẩm"} subtitle="Kiểm duyệt nội dung ảnh" onClose={onClose}>
      <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
        <label><span>Lý do (tùy chọn)</span><textarea value={reason} onChange={(e) => setReason(e.target.value)} /></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang lưu…" : decision === "APPROVED" ? "Duyệt ảnh" : "Từ chối ảnh"}</button></footer>
      </form>
    </Modal>
  );
}

function AddProductImageModal({ productId, onClose, onDone }: { productId: string; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [file, setFile] = useState<File | null>(null);
  const [altText, setAltText] = useState("");
  const [role, setRole] = useState("GALLERY");
  const [position, setPosition] = useState("0");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (!file) { setError("Vui lòng chọn ảnh để tải lên."); return; }
    setBusy(true);
    setError("");
    try {
      const uploaded = await adminMediaService.directUpload(file, "CATALOG_PRODUCT");
      if (!uploaded.objectKey) throw new Error("Ảnh đã tải lên nhưng chưa gắn được vào sản phẩm. Hãy thử lại.");
      await adminCatalogService.addProductImage(productId, { objectKey: uploaded.objectKey, altText: altText.trim() || file.name, role, position: Number(position) || 0 });
      await onDone("Đã thêm ảnh sản phẩm.");
    } catch (cause) {
      setError(errorMessage(cause, "Không thể thêm ảnh sản phẩm."));
      setBusy(false);
    }
  }

  return (
    <Modal title="Thêm ảnh sản phẩm" subtitle="Tải ảnh lên thư viện rồi gắn vào sản phẩm" onClose={onClose}>
      <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
        <label><span>Ảnh sản phẩm *</span><FilePicker accept="image/jpeg,image/png,image/webp" buttonLabel="Chọn ảnh" ariaLabel="Ảnh sản phẩm" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></label>
        <label><span>Mô tả ảnh</span><input value={altText} onChange={(e) => setAltText(e.target.value)} /></label>
        <label><span>Vai trò</span><select value={role} onChange={(e) => setRole(e.target.value)}><option value="COVER">Ảnh bìa</option><option value="GALLERY">Thư viện</option><option value="THUMBNAIL">Ảnh thu nhỏ</option></select></label>
        <label><span>Vị trí hiển thị</span><input type="number" min="0" value={position} onChange={(e) => setPosition(e.target.value)} /></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang tải…" : "Thêm ảnh"}</button></footer>
      </form>
    </Modal>
  );
}

function StockModal({ onClose }: { onClose: () => void }) {
  const [q, setQ] = useState("");
  const [linked, setLinked] = useState("ALL");
  const [page, setPage] = useState(1);
  const [data, setData] = useState<StockProjectionPage | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const loadStock = useCallback(async (targetPage: number, query: string, linkedValue: string) => {
    setLoading(true);
    setError("");
    try {
      const params: { q?: string; linked?: boolean; page: number; pageSize: number } = { page: targetPage, pageSize: PAGE_SIZE };
      if (query.trim()) params.q = query.trim();
      if (linkedValue !== "ALL") params.linked = linkedValue === "true";
      const result = await adminCatalogService.stockProjections(params);
      setData(result);
      setPage(result.page || targetPage);
    } catch (cause) {
      setError(errorMessage(cause, "Không thể tải tồn kho SKU."));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(() => loadStock(1, "", "ALL"));
    return () => { if (timer.current) clearTimeout(timer.current); };
  }, [loadStock]);

  function handleQuery(value: string) {
    setQ(value);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => { void loadStock(1, value, linked); }, 300);
  }
  function handleLinked(value: string) {
    if (timer.current) clearTimeout(timer.current);
    setLinked(value);
    void loadStock(1, q, value);
  }

  const totalPages = Math.max(1, Math.ceil((data?.total ?? 0) / PAGE_SIZE));

  return (
    <Modal title="Tồn kho SKU" subtitle="Dự phóng tồn kho đã đồng bộ từ Inventory" onClose={onClose}>
      <div className="admin-action-form">
        <label><span>Tìm theo mã SKU</span><input value={q} onChange={(e) => handleQuery(e.target.value)} placeholder="Mã SKU tồn kho…" /></label>
        <label><span>Trạng thái liên kết</span><select value={linked} onChange={(e) => handleLinked(e.target.value)}><option value="ALL">Tất cả</option><option value="true">Đã liên kết</option><option value="false">Chưa liên kết</option></select></label>
        {error ? <div className="admin-inline-error">{error}</div> : null}
        {loading ? <div className="admin-modal-loading">Đang tải tồn kho…</div> : data ? (
          <>
            <div className="admin-table-wrap">
              <table className="admin-table">
                <thead><tr><th>Mã SKU tồn kho</th><th>Tồn kho có thể bán</th><th>Đã liên kết</th><th>Đồng bộ lúc</th></tr></thead>
                <tbody>
                  {data.items.map((item) => (
                    <tr key={item.skuCode}>
                      <td><strong>{item.skuCode}</strong></td>
                      <td>{item.sellableQuantity}</td>
                      <td>{item.linkedVariantCount}</td>
                      <td>{item.syncedAt ? DATE_TIME.format(new Date(item.syncedAt)) : "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {!data.items.length ? <div className="admin-empty"><h3>Không có bản ghi tồn kho</h3><p>Hãy thay đổi từ khóa hoặc bộ lọc liên kết.</p></div> : null}
            </div>
            <footer className="admin-pagination"><span>Trang {page} / {totalPages} · Tổng {data.total}</span><div><button type="button" disabled={page <= 1} aria-label="Trang trước" onClick={() => void loadStock(page - 1, q, linked)}>‹</button><button className="active" type="button">{page}</button><button type="button" disabled={page >= totalPages} aria-label="Trang sau" onClick={() => void loadStock(page + 1, q, linked)}>›</button></div></footer>
          </>
        ) : null}
        <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Đóng</button></footer>
      </div>
    </Modal>
  );
}

function slugify(value: string) { return value.normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/đ/g, "d").replace(/Đ/g, "D").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, ""); }
function ImagePicker({ label, currentUrl, file, onFile }: { label: string; currentUrl?: string | null; file: File | null; onFile: (file: File | null) => void }) {
  const preview = file ? URL.createObjectURL(file) : currentUrl;
  return <label><span>{label}</span>{preview ? <img src={preview} alt="Ảnh xem trước" style={{ width: 160, height: 120, objectFit: "cover", borderRadius: 6 }} /> : <small>Chưa có ảnh. Chọn ảnh JPEG, PNG hoặc WebP để tải lên.</small>}<FilePicker accept="image/jpeg,image/png,image/webp" buttonLabel="Chọn ảnh" ariaLabel={label} onChange={(e) => onFile(e.target.files?.[0] ?? null)} /><small>Ảnh mới sẽ được tải vào thư viện ảnh &amp; tệp rồi gắn vào mục này khi lưu.</small></label>;
}
function ProductFormModal({ product, categories, onClose, onDone }: { product: AdminProductSummary | null; categories: Array<{ categoryId: string; categoryName: string }>; onClose: () => void; onDone: (msg: string) => Promise<void> }) {
  const [name, setName] = useState(product?.name ?? ""); const [categoryId, setCategoryId] = useState(product?.categoryId ?? categories[0]?.categoryId ?? "");
  const [slug, setSlug] = useState(""); const [description, setDescription] = useState(""); const [ingredients, setIngredients] = useState(""); const [storageGuide, setStorageGuide] = useState("");
  const [ocopStar, setOcopStar] = useState(""); const [ocopCertificateNo, setOcopCertificateNo] = useState(""); const [story, setStory] = useState("");
  const [coverUrl, setCoverUrl] = useState<string | null>(null); const [imageFile, setImageFile] = useState<File | null>(null); const [imageAlt, setImageAlt] = useState("");
  const [loadingDetail, setLoadingDetail] = useState(Boolean(product)); const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  const [detailSkus, setDetailSkus] = useState<AdminProductSku[]>([]);
  const [productRevision, setProductRevision] = useState(product?.revision ?? 0);
  const [createdProductId, setCreatedProductId] = useState<string | null>(null);
  const [variantsDirty, setVariantsDirty] = useState(false);
  const [variantNotice, setVariantNotice] = useState("");
  const [createSkuOpen, setCreateSkuOpen] = useState(false);
  const [patchSkuTarget, setPatchSkuTarget] = useState<AdminProductSku | null>(null);
  const [priceSkuTarget, setPriceSkuTarget] = useState<AdminProductSku | null>(null);
  const editableProductId = product?.productId ?? createdProductId;
  async function reloadProductDetail(pid: string) {
    const detail = await adminCatalogService.product(pid);
    setDetailSkus(detail.skus);
    setProductRevision(detail.revision);
    return detail;
  }
  async function afterVariantChange(msg: string) {
    if (!editableProductId) return null;
    setVariantNotice(msg);
    setVariantsDirty(true);
    try { return await reloadProductDetail(editableProductId); } catch { return null; }
  }
  async function handleClose() {
    if (variantsDirty || createdProductId) await onDone(variantNotice || (createdProductId ? `Đã tạo sản phẩm ${name}.` : "Đã cập nhật biến thể."));
    else onClose();
  }
  useEffect(() => { if (!product) return; let alive = true;
    adminCatalogService.product(product.productId).then((detail) => { if (!alive) return;
      setName(detail.name); setCategoryId(detail.categoryId); setSlug(detail.slug); setDescription(detail.description || detail.longDescription || detail.shortDescription);
      setIngredients(detail.foodInformation?.ingredients ?? ""); setStorageGuide(detail.foodInformation?.storageInstructions ?? "");
      setOcopStar(detail.ocopStar ? String(detail.ocopStar) : ""); setOcopCertificateNo(detail.ocopCertificateNo); setStory(detail.story);
      setCoverUrl(detail.coverImageUrl); setImageAlt(detail.coverImageAlt);
      setDetailSkus(detail.skus); setProductRevision(detail.revision);
    }).catch((cause) => { if (alive) setError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải thông tin sản phẩm để sửa."); }).finally(() => { if (alive) setLoadingDetail(false); });
    return () => { alive = false; }; }, [product]);
  async function submit(event: React.FormEvent) { event.preventDefault(); setBusy(true); setError("");
    try { const input = { categoryId, name: name.trim(), slug: slug.trim() || slugify(name), description: description.trim() || undefined, ingredients: ingredients.trim() || undefined, storageGuide: storageGuide.trim() || undefined, ocopStar: ocopStar ? Number(ocopStar) : undefined, ocopCertificateNo: ocopCertificateNo.trim() || undefined, story: story.trim() || undefined };
      const existingId = product?.productId ?? createdProductId ?? null;
      let productId: string | null = existingId;
      if (existingId) await adminCatalogService.updateProduct(existingId, { ...input, expectedVersion: productRevision });
      else { const created = await adminCatalogService.createProduct(input) as { data?: { productId?: string }; productId?: string }; productId = created.data?.productId ?? created.productId ?? null; if (!productId) throw new Error("Không lấy được mã sản phẩm vừa tạo."); }
      if (imageFile && productId) { const uploaded = await adminMediaService.directUpload(imageFile, "CATALOG_PRODUCT");
        if (!uploaded.objectKey) throw new Error("Ảnh đã tải lên nhưng chưa gắn được vào sản phẩm. Hãy thử lưu lại.");
        await adminCatalogService.addProductImage(productId, { objectKey: uploaded.objectKey, altText: imageAlt.trim() || name.trim(), role: "COVER", position: 0 }); }
      if (!existingId) {
        if (!productId) throw new Error("Không lấy được mã sản phẩm vừa tạo.");
        setCreatedProductId(productId);
        setVariantsDirty(true);
        setVariantNotice(`Đã tạo sản phẩm ${name}. Thêm biến thể bên dưới, rồi bấm Đóng.`);
        await reloadProductDetail(productId);
        setBusy(false);
        return;
      }
      await onDone(`Đã cập nhật sản phẩm ${name}.`);
    } catch (cause) { setError(cause instanceof AdminCatalogApiError ? cause.message : cause instanceof Error ? cause.message : "Không thể lưu sản phẩm."); setBusy(false); } }
  return <Modal title={editableProductId ? `Sửa sản phẩm · ${product?.name ?? name}` : "Tạo sản phẩm"} subtitle="Thông tin, nội dung giới thiệu, ảnh đại diện và biến thể (SKU)" onClose={() => void handleClose()}><><form className="admin-action-form" onSubmit={(e) => void submit(e)}>
    {loadingDetail ? <div className="admin-modal-loading">Đang tải thông tin sản phẩm…</div> : null}
    <label><span>Tên sản phẩm *</span><input value={name} onChange={(e) => setName(e.target.value)} required /></label>
    <label><span>Danh mục *</span><select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} required>{categories.map((c) => <option value={c.categoryId} key={c.categoryId}>{c.categoryName}</option>)}</select></label>
    <label><span>Đường dẫn thân thiện (slug)</span><input value={slug} onChange={(e) => setSlug(e.target.value)} placeholder={slugify(name) || "tu-dong-theo-ten"} /></label>
    <label><span>Mô tả sản phẩm</span><textarea value={description} onChange={(e) => setDescription(e.target.value)} /></label>
    <label><span>Thành phần</span><textarea value={ingredients} onChange={(e) => setIngredients(e.target.value)} /></label>
    <label><span>Hướng dẫn bảo quản</span><textarea value={storageGuide} onChange={(e) => setStorageGuide(e.target.value)} /></label>
    <label><span>Hạng sao OCOP</span><select value={ocopStar} onChange={(e) => setOcopStar(e.target.value)}><option value="">Chưa xếp hạng</option><option value="3">3 sao</option><option value="4">4 sao</option><option value="5">5 sao</option></select></label>
    <label><span>Số chứng nhận OCOP</span><input value={ocopCertificateNo} onChange={(e) => setOcopCertificateNo(e.target.value)} /></label>
    <label><span>Câu chuyện sản phẩm</span><textarea value={story} onChange={(e) => setStory(e.target.value)} /></label>
    <ImagePicker label="Ảnh đại diện sản phẩm" currentUrl={coverUrl} file={imageFile} onFile={setImageFile} />
    <label><span>Mô tả ảnh (cho người khiếm thị)</span><input value={imageAlt} onChange={(e) => setImageAlt(e.target.value)} placeholder={name} /></label>
    {editableProductId ? (
      <section>
        <header className="admin-section-heading"><div><h3>Biến thể (SKU)</h3><p>Thêm, sửa biến thể và giá theo từng SKU ngay trong form này.</p></div><button className="admin-primary-button" type="button" onClick={() => setCreateSkuOpen(true)}>Thêm biến thể</button></header>
        {variantNotice ? <p className="admin-section-note">✓ {variantNotice}</p> : null}
        {detailSkus.length ? (
          <div className="admin-table-wrap"><table className="admin-table admin-permission-table admin-sku-table"><thead><tr><th>SKU</th><th>Mã tồn kho</th><th>Thuộc tính</th><th>Quy cách</th><th>Giá cơ bản</th><th>Trạng thái bán</th><th>Cập nhật</th><th>Tùy chọn</th></tr></thead><tbody>
            {detailSkus.map((sku) => (
              <tr key={sku.skuId}>
                <td><strong>{sku.label}</strong><small>{sku.skuCode}</small></td>
                <td>{sku.inventorySkuCode || "—"}</td>
                <td>{sku.weightGrams ? `${sku.weightGrams} g` : "—"}{sku.flavor ? ` · ${sku.flavor}` : ""}</td>
                <td>{sku.packageType}</td>
                <td>{MONEY.format(sku.basePriceVnd)}</td>
                <td><span className={`admin-status product-${sku.saleStatus.toLowerCase()}`}>{sku.saleStatusLabel}</span></td>
                <td>{DATE_TIME.format(new Date(sku.updatedAt))}</td>
                <td>
                  <button className="admin-secondary-button" type="button" onClick={() => setPatchSkuTarget(sku)}>Sửa</button>{" "}
                  <button className="admin-secondary-button" type="button" onClick={() => setPriceSkuTarget(sku)}>Giá</button>
                </td>
              </tr>
            ))}
          </tbody></table></div>
        ) : <p className="admin-empty">Sản phẩm chưa có biến thể nào. Bấm nút Thêm biến thể để tạo SKU đầu tiên.</p>}
      </section>
    ) : <p className="admin-section-note">Lưu sản phẩm trước, sau đó thêm biến thể (SKU) cho sản phẩm ngay trong form này.</p>}
    {error ? <div className="admin-inline-error">{error}</div> : null}
    <footer><button className="admin-secondary-button" type="button" onClick={() => void handleClose()}>{editableProductId && !product ? "Đóng" : "Hủy"}</button><button className="admin-primary-button" type="submit" disabled={busy || loadingDetail}>{busy ? "Đang lưu…" : "Lưu sản phẩm"}</button></footer></form>
    {editableProductId && createSkuOpen ? <SkuCreateModal productId={editableProductId} onClose={() => setCreateSkuOpen(false)} onDone={async (msg) => { setCreateSkuOpen(false); await afterVariantChange(msg); }} /> : null}
    {editableProductId && patchSkuTarget ? <SkuPatchModal productId={editableProductId} sku={patchSkuTarget} onClose={() => setPatchSkuTarget(null)} onDone={async (msg) => { setPatchSkuTarget(null); await afterVariantChange(msg); }} /> : null}
    {editableProductId && priceSkuTarget ? <SkuPriceModal productId={editableProductId} sku={priceSkuTarget} onClose={() => setPriceSkuTarget(null)} onDone={async (msg) => { const refreshed = await afterVariantChange(msg); if (refreshed) { const next = refreshed.skus.find((item) => item.skuId === priceSkuTarget.skuId); if (next) setPriceSkuTarget(next); } }} /> : null}
    </></Modal>;
}
function CategoriesModal({ onClose, onChanged }: { onClose: () => void; onChanged: () => void }) {
  const [items, setItems] = useState<AdminCategory[]>([]); const [menuId, setMenuId] = useState("");
  const [menuPos, setMenuPos] = useState<{ top: number; left: number } | null>(null);
  // Anchor the row menu to the button with fixed positioning: the categories table sits inside a
  // scrolling modal, so an absolutely positioned menu is clipped and drifts from the button.
  function toggleMenu(item: AdminCategory, button: HTMLButtonElement) {
    if (menuId === item.categoryId) { setMenuId(""); setMenuPos(null); return; }
    const rect = button.getBoundingClientRect();
    const menuHeight = 110;
    const top = rect.bottom + 6 + menuHeight > window.innerHeight ? Math.max(8, rect.top - menuHeight - 6) : rect.bottom + 6;
    setMenuPos({ top, left: Math.max(8, rect.right - 190) });
    setMenuId(item.categoryId);
  }
  useEffect(() => {
    if (!menuId) return;
    const close = () => { setMenuId(""); setMenuPos(null); };
    window.addEventListener("resize", close);
    window.addEventListener("scroll", close, true);
    return () => { window.removeEventListener("resize", close); window.removeEventListener("scroll", close, true); };
  }, [menuId]);
  const [formTarget, setFormTarget] = useState<AdminCategory | "new" | null>(null);
  const [error, setError] = useState("");
  const reload = useCallback(async () => { try { setItems((await adminCatalogService.categories()).items); } catch (cause) { setError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải danh mục."); } }, []);
  useEffect(() => { void Promise.resolve().then(reload); }, [reload]);
  return <Modal title="Danh mục sản phẩm" subtitle="Bấm nút ba chấm ở mỗi danh mục để sửa hoặc xóa" onClose={onClose}><div className="admin-action-form">
    <div><button className="admin-primary-button" type="button" onClick={() => setFormTarget("new")}>Thêm danh mục</button></div>
    {error ? <div className="admin-inline-error">{error}</div> : null}
    <div className="admin-table-wrap"><table className="admin-table"><thead><tr><th>Ảnh</th><th>Danh mục</th><th>Sản phẩm</th><th>Trạng thái</th><th aria-label="Tùy chọn" /></tr></thead><tbody>
    {items.map((item) => <tr key={item.categoryId}><td><CategoryThumb category={item} /></td><td><strong>{item.name}</strong><small>{item.description || item.slug}</small></td><td>{item.productCount}</td><td>{item.isActive ? "Đang hoạt động" : "Đã tắt"}</td><td className="admin-action-cell"><button type="button" aria-label={`Tùy chọn ${item.name}`} aria-haspopup="menu" aria-expanded={menuId === item.categoryId} onClick={(event) => toggleMenu(item, event.currentTarget)}>•••</button>{menuId === item.categoryId && menuPos ? <div className="admin-row-menu admin-row-menu-fixed" role="menu" style={{ top: menuPos.top, left: menuPos.left }}><button type="button" onClick={() => { setMenuId(""); setFormTarget(item); }}>Sửa danh mục</button><button type="button" onClick={() => { setMenuId(""); if (window.confirm(`Xóa danh mục ${item.name}?`)) void adminCatalogService.deleteCategory(item.categoryId).then(async () => { await reload(); onChanged(); }).catch((cause) => setError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể xóa danh mục (có thể đang có sản phẩm hoặc danh mục con).")); }}>Xóa danh mục</button></div> : null}</td></tr>)}
    </tbody></table></div>
    <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Đóng</button></footer></div>
    {formTarget ? <CategoryFormPopup category={formTarget === "new" ? null : formTarget} items={items} onClose={() => setFormTarget(null)} onDone={async () => { setFormTarget(null); await reload(); onChanged(); }} /> : null}
  </Modal>;
}
function CategoryFormPopup({ category, items, onClose, onDone }: { category: AdminCategory | null; items: AdminCategory[]; onClose: () => void; onDone: () => Promise<void> }) {
  const [name, setName] = useState(category?.name ?? ""); const [description, setDescription] = useState(category?.description ?? "");
  const [slug, setSlug] = useState(category?.slug ?? ""); const [parentId, setParentId] = useState(category?.parentId ?? "");
  const [position, setPosition] = useState(String(category?.position ?? 0)); const [isActive, setIsActive] = useState(category?.isActive ?? true);
  const [imageUrl, setImageUrl] = useState(category?.imageUrl ?? ""); const [imageFile, setImageFile] = useState<File | null>(null);
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  async function submit(event: React.FormEvent) { event.preventDefault(); setBusy(true); setError("");
    try { let nextImageUrl = imageUrl.trim() || undefined;
      if (imageFile) { const uploaded = await adminMediaService.directUpload(imageFile, "CATALOG_CATEGORY"); nextImageUrl = uploaded.objectKey ?? nextImageUrl; }
      const input = { name: name.trim(), slug: slug.trim() || slugify(name), description: description.trim() || undefined, parentId: parentId || undefined, imageUrl: nextImageUrl, position: Number(position) || 0, isActive };
      if (category) await adminCatalogService.updateCategory(category.categoryId, { ...input, expectedVersion: category.version });
      else await adminCatalogService.createCategory(input);
      await onDone();
    } catch (cause) { setError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể lưu danh mục."); setBusy(false); } }
  return <Modal title={category ? `Sửa danh mục · ${category.name}` : "Thêm danh mục"} subtitle="Thông tin và ảnh danh mục" onClose={onClose}>
    <form className="admin-action-form" onSubmit={(e) => void submit(e)}>
    <label><span>Tên danh mục *</span><input value={name} onChange={(e) => setName(e.target.value)} required /></label>
    <label><span>Đường dẫn thân thiện (slug)</span><input value={slug} onChange={(e) => setSlug(e.target.value)} placeholder={slugify(name) || "tu-dong-theo-ten"} /></label>
    <label><span>Mô tả danh mục</span><textarea value={description} onChange={(e) => setDescription(e.target.value)} /></label>
    <label><span>Danh mục cha</span><select value={parentId} onChange={(e) => setParentId(e.target.value)}><option value="">Không có (danh mục gốc)</option>{items.filter((i) => i.categoryId !== category?.categoryId).map((i) => <option value={i.categoryId} key={i.categoryId}>{i.name}</option>)}</select></label>
    <label><span>Thứ tự hiển thị</span><input type="number" min="0" value={position} onChange={(e) => setPosition(e.target.value)} /></label>
    <label><span>Trạng thái</span><select value={isActive ? "on" : "off"} onChange={(e) => setIsActive(e.target.value === "on")}><option value="on">Đang hoạt động</option><option value="off">Đã tắt</option></select></label>
    <ImagePicker label="Ảnh danh mục" currentUrl={imageUrl && /^https?:\/\//.test(imageUrl) ? imageUrl : null} file={imageFile} onFile={setImageFile} />
    <label><span>Hoặc dán liên kết ảnh có sẵn</span><input value={/^https?:\/\//.test(imageUrl) ? imageUrl : ""} onChange={(e) => setImageUrl(e.target.value)} placeholder="https://…" /></label>
    {error ? <div className="admin-inline-error">{error}</div> : null}
    <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy}>{busy ? "Đang lưu…" : category ? "Lưu danh mục" : "Thêm danh mục"}</button></footer></form></Modal>;
}
