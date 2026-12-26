"use client";

import { FilePicker } from "@/components/file-picker";

import { SearchIcon } from "@/components/layout/icons";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { AdminCategory, AdminProductDetail, AdminProductList, AdminProductSummary, ProductSaleStatus } from "@/features/employee/catalog/types";
import { AdminCatalogApiError } from "@/features/employee/catalog/types";
import { adminCatalogService } from "@/features/employee/catalog/service";
import { adminMediaService } from "@/features/employee/media/service";

const DATE_TIME = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });
const MONEY = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });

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
  const [productForm, setProductForm] = useState<AdminProductSummary | "new" | null>(null);
  const [categoriesOpen, setCategoriesOpen] = useState(false);
  const load = useCallback(async () => { setLoading(true); setLoadError(""); try { setData(await adminCatalogService.products()); } catch (cause) { setLoadError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải danh mục sản phẩm."); } finally { setLoading(false); } }, []);
  useEffect(() => { void Promise.resolve().then(load); }, [load]);
  const filtered = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase("vi");
    return data?.items.filter((item) => (status === "ALL" || item.saleStatus === status) && (category === "ALL" || item.categoryId === category) && (foodState === "ALL" || item.foodInformationComplete === (foodState === "COMPLETE")) && (!needle || [item.productId, item.name, item.categoryName].some((value) => value.toLocaleLowerCase("vi").includes(needle)))) ?? [];
  }, [category, data, foodState, query, status]);
  async function openDetail(item: AdminProductSummary) { setMenuId(""); setSelected(item); setDetail(null); setDetailError(""); setDetailLoading(true); try { const result = await adminCatalogService.product(item.productId); setDetail({ ...result, ...item, foodInformation: item.foodInformationComplete ? result.foodInformation : null }); } catch (cause) { setDetailError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải chi tiết sản phẩm."); } finally { setDetailLoading(false); } }
  if (loading) return <div className="admin-page"><div className="admin-page-skeleton"><div /><div /><div /></div></div>;
  if (!data) return <div className="admin-page"><section className="admin-error-state"><span>!</span><h1>Chưa thể tải danh mục sản phẩm</h1><p>{loadError}</p><button className="admin-primary-button" onClick={() => void load()}>Thử lại</button></section></div>;
  return <div className="admin-page"><header className="admin-page-header"><div><nav>Admin <span>›</span> Danh mục <span>›</span> Sản phẩm và biến thể</nav><h1>Quản lý Sản phẩm và biến thể</h1><p>Xem và cập nhật sản phẩm, biến thể, giá cơ bản, thông tin thực phẩm và trạng thái bán.</p></div><div className="admin-page-actions"><button className="admin-primary-button" type="button" onClick={() => setProductForm("new")}>Tạo sản phẩm</button><button className="admin-secondary-button" type="button" onClick={() => setCategoriesOpen(true)}>Danh mục</button><button className="admin-secondary-button" type="button" onClick={() => void load()}>Làm mới</button></div></header>
    {notice ? <p className="admin-section-note">✓ {notice}</p> : null}<section className="admin-summary-grid"><article><span>Tổng sản phẩm</span><strong>{data.statusCounts.filter((item) => item.status !== "ALL").reduce((sum, item) => sum + item.count, 0) || data.items.length}</strong><small>Trong danh mục hiện tại</small></article><article><span>Đang bán</span><strong>{data.statusCounts.find((item) => item.status === "ON_SALE")?.count ?? data.items.filter((item) => item.saleStatus === "ON_SALE").length}</strong><small>Vẫn phụ thuộc tồn kho và Batch hợp lệ</small></article><article><span>Tổng SKU</span><strong>{data.items.reduce((sum, item) => sum + item.skuCount, 0)}</strong><small>Giá và quy cách quản lý theo SKU</small></article><article><span>Thiếu thông tin thực phẩm</span><strong>{data.items.filter((item) => !item.foodInformationComplete).length}</strong><small>Chưa đủ thông tin để công khai</small></article></section>
    <section className="admin-list-card"><div className="admin-status-tabs" role="tablist" aria-label="Lọc theo trạng thái bán">{data.statusCounts.map((item) => <button className={status === item.status ? "active" : ""} type="button" role="tab" aria-selected={status === item.status} onClick={() => setStatus(item.status)} key={item.status}>{item.label}<b>{item.count}</b></button>)}</div><div className="admin-list-toolbar"><label className="admin-table-search"><span aria-hidden="true"><SearchIcon /></span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Tìm theo tên sản phẩm hoặc danh mục…" /></label><label><span className="sr-only">Danh mục</span><select value={category} onChange={(event) => setCategory(event.target.value)}><option value="ALL">Tất cả danh mục</option>{data.categories.map((item) => <option value={item.categoryId} key={item.categoryId}>{item.categoryName}</option>)}</select></label><label><span className="sr-only">Thông tin thực phẩm</span><select value={foodState} onChange={(event) => setFoodState(event.target.value)}><option value="ALL">Mọi trạng thái dữ liệu</option><option value="COMPLETE">Đủ thông tin thực phẩm</option><option value="INCOMPLETE">Thiếu thông tin thực phẩm</option></select></label><button className="admin-filter-reset" type="button" onClick={() => { setQuery(""); setCategory("ALL"); setFoodState("ALL"); setStatus("ALL"); }}>Đặt lại</button></div><div className="admin-table-meta"><span>Hiển thị <strong>{filtered.length}</strong> sản phẩm</span><span>Tính lúc {DATE_TIME.format(new Date(data.calculatedAt))}</span></div>
      <div className="admin-table-wrap"><table className="admin-table admin-product-table"><thead><tr><th>Sản phẩm</th><th>Danh mục</th><th>Trạng thái bán</th><th>SKU</th><th>Giá cơ bản từ</th><th>Thông tin thực phẩm</th><th>Cập nhật</th><th aria-label="Tùy chọn" /></tr></thead><tbody>{filtered.map((item) => <tr key={item.productId}><td><span style={{ display: "flex", alignItems: "center", gap: 10 }}><ProductThumb product={item} /><strong>{item.name}</strong></span></td><td>{item.categoryName}</td><td><ProductStatus product={item} /></td><td><strong>{item.onSaleSkuCount}/{item.skuCount}</strong><small>SKU đang bán</small></td><td>{item.basePriceFromVnd === null ? "—" : MONEY.format(item.basePriceFromVnd)}</td><td><span className={`admin-data-state ${item.foodInformationComplete ? "complete" : "incomplete"}`}>{item.foodInformationComplete ? "Đầy đủ" : "Cần bổ sung"}</span></td><td>{DATE_TIME.format(new Date(item.updatedAt))}</td><td className="admin-action-cell"><button type="button" aria-label={`Tùy chọn ${item.name}`} onClick={() => setMenuId((current) => current === item.productId ? "" : item.productId)}>•••</button>{menuId === item.productId ? <div className="admin-row-menu"><button type="button" onClick={() => void openDetail(item)}>Xem chi tiết sản phẩm</button><button type="button" onClick={() => { setMenuId(""); setProductForm(item); }}>Sửa sản phẩm</button><button type="button" onClick={() => { setMenuId(""); if (window.confirm(`Lưu trữ (xóa mềm) sản phẩm ${item.name}?`)) void adminCatalogService.archiveProduct(item.productId, item.revision).then(async () => { setNotice(`Đã lưu trữ ${item.name}.`); await load(); }).catch((cause) => setNotice(cause instanceof AdminCatalogApiError ? cause.message : "Không thể lưu trữ sản phẩm.")); }}>Lưu trữ sản phẩm</button></div> : null}</td></tr>)}</tbody></table>{!filtered.length ? <div className="admin-empty"><h3>Không có sản phẩm phù hợp</h3><p>Hãy thay đổi trạng thái, từ khóa hoặc bộ lọc hiện tại.</p></div> : null}</div><footer className="admin-pagination"><span>Trang 1 / 1</span><div><button disabled>‹</button><button className="active">1</button><button disabled>›</button></div></footer></section>
    {productForm ? <ProductFormModal product={productForm === "new" ? null : productForm} categories={data.categories} onClose={() => setProductForm(null)} onDone={async (msg) => { setProductForm(null); setNotice(msg); await load(); }} /> : null}
    {categoriesOpen ? <CategoriesModal onClose={() => setCategoriesOpen(false)} onChanged={() => void load()} /> : null}
    {selected ? <Modal title={selected.name} subtitle="Chi tiết sản phẩm" onClose={() => setSelected(null)}>{detailLoading ? <div className="admin-modal-loading">Đang tải thông tin sản phẩm…</div> : detail ? <><ProductDetailContent detail={detail} /><details className="staff-references"><summary>Mã sản phẩm</summary>{selected.productId}</details></> : <div className="admin-inline-error">{detailError}</div>}</Modal> : null}
  </div>;
}

function ProductDetailContent({ detail }: { detail: AdminProductDetail }) {
  return <div className="admin-product-detail"><div className="admin-detail-summary"><ProductStatus product={detail} /><span>{detail.categoryName}</span><span>Phiên bản {detail.revision}</span></div><div className="admin-detail-grid"><section><h3>Thông tin sản phẩm</h3><dl><div><dt>Tên sản phẩm</dt><dd>{detail.name}</dd></div><div><dt>Mô tả ngắn</dt><dd>{detail.shortDescription}</dd></div><div><dt>Mô tả đầy đủ</dt><dd>{detail.longDescription}</dd></div><div><dt>Ảnh đại diện</dt><dd><ProductThumb product={detail} size={120} /></dd></div></dl></section><section><h3>Thông tin thực phẩm</h3>{detail.foodInformation ? <dl><div><dt>Thành phần</dt><dd>{detail.foodInformation.ingredients}</dd></div><div><dt>Dị ứng</dt><dd>{detail.foodInformation.allergenStatement || "Không khai báo"}</dd></div><div><dt>Bảo quản</dt><dd>{detail.foodInformation.storageInstructions}</dd></div><div><dt>Ngày sản xuất</dt><dd>{detail.foodInformation.manufacturingDatePolicy}</dd></div><div><dt>Hạn sử dụng</dt><dd>{detail.foodInformation.shelfLifeDescription}</dd></div></dl> : <div className="admin-inline-error">Thông tin thực phẩm chưa đầy đủ.</div>}</section></div><section><header className="admin-section-heading"><div><h3>Biến thể sản phẩm</h3><p>Giá, khối lượng và quy cách được quản lý độc lập theo SKU.</p></div><strong>{detail.skus.length} SKU</strong></header><div className="admin-table-wrap"><table className="admin-permission-table admin-sku-table"><thead><tr><th>SKU</th><th>Thuộc tính</th><th>Quy cách</th><th>Giá cơ bản</th><th>Trạng thái bán</th><th>Cập nhật</th></tr></thead><tbody>{detail.skus.map((sku) => <tr key={sku.skuId}><td><strong>{sku.label}</strong><small>{sku.skuCode}</small></td><td>{sku.weightGrams ? `${sku.weightGrams} g` : "—"}{sku.flavor ? ` · ${sku.flavor}` : ""}</td><td>{sku.packageType}</td><td>{MONEY.format(sku.basePriceVnd)}</td><td><span className={`admin-status product-${sku.saleStatus.toLowerCase()}`}>{sku.saleStatusLabel}</span></td><td>{DATE_TIME.format(new Date(sku.updatedAt))}</td></tr>)}</tbody></table></div></section><footer>Giá trên đây là giá cơ bản của SKU. Tồn kho, lô hàng và hạn sử dụng thực tế được quản lý ở phần tồn kho.</footer></div>;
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
  useEffect(() => { if (!product) return; let alive = true;
    adminCatalogService.product(product.productId).then((detail) => { if (!alive) return;
      setName(detail.name); setCategoryId(detail.categoryId); setSlug(detail.slug); setDescription(detail.description || detail.longDescription || detail.shortDescription);
      setIngredients(detail.foodInformation?.ingredients ?? ""); setStorageGuide(detail.foodInformation?.storageInstructions ?? "");
      setOcopStar(detail.ocopStar ? String(detail.ocopStar) : ""); setOcopCertificateNo(detail.ocopCertificateNo); setStory(detail.story);
      setCoverUrl(detail.coverImageUrl); setImageAlt(detail.coverImageAlt);
    }).catch((cause) => { if (alive) setError(cause instanceof AdminCatalogApiError ? cause.message : "Không thể tải thông tin sản phẩm để sửa."); }).finally(() => { if (alive) setLoadingDetail(false); });
    return () => { alive = false; }; }, [product]);
  async function submit(event: React.FormEvent) { event.preventDefault(); setBusy(true); setError("");
    try { const input = { categoryId, name: name.trim(), slug: slug.trim() || slugify(name), description: description.trim() || undefined, ingredients: ingredients.trim() || undefined, storageGuide: storageGuide.trim() || undefined, ocopStar: ocopStar ? Number(ocopStar) : undefined, ocopCertificateNo: ocopCertificateNo.trim() || undefined, story: story.trim() || undefined };
      let productId = product?.productId;
      if (product) await adminCatalogService.updateProduct(product.productId, { ...input, expectedVersion: product.revision });
      else { const created = await adminCatalogService.createProduct(input) as { data?: { productId?: string }; productId?: string }; productId = created.data?.productId ?? created.productId; }
      if (imageFile && productId) { const uploaded = await adminMediaService.directUpload(imageFile, "CATALOG_PRODUCT");
        if (!uploaded.objectKey) throw new Error("Ảnh đã tải lên nhưng chưa gắn được vào sản phẩm. Hãy thử lưu lại.");
        await adminCatalogService.addProductImage(productId, { objectKey: uploaded.objectKey, altText: imageAlt.trim() || name.trim(), role: "COVER", position: 0 }); }
      await onDone(product ? `Đã cập nhật sản phẩm ${name}.` : `Đã tạo sản phẩm ${name}.`);
    } catch (cause) { setError(cause instanceof AdminCatalogApiError ? cause.message : cause instanceof Error ? cause.message : "Không thể lưu sản phẩm."); setBusy(false); } }
  return <Modal title={product ? `Sửa sản phẩm · ${product.name}` : "Tạo sản phẩm"} subtitle="Thông tin, nội dung giới thiệu và ảnh đại diện" onClose={onClose}><form className="admin-action-form" onSubmit={(e) => void submit(e)}>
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
    {error ? <div className="admin-inline-error">{error}</div> : null}
    <footer><button className="admin-secondary-button" type="button" onClick={onClose}>Hủy</button><button className="admin-primary-button" type="submit" disabled={busy || loadingDetail}>{busy ? "Đang lưu…" : "Lưu sản phẩm"}</button></footer></form></Modal>;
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
