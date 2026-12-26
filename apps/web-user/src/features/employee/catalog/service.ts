import type {
  AdminCategoryList,
  AdminPriceRecord,
  AdminProductDetail,
  AdminProductList,
  AdminProductListParams,
  AdminProductVariantDetail,
  CategoryWriteInput,
  PriceScheduleInput,
  PriceUpdateInput,
  ProductImagePatchInput,
  ProductImageReviewInput,
  ProductTransitionAction,
  ProductWriteInput,
  SkuCreateInput,
  SkuPatchInput,
  StockProjectionPage
} from "@/features/employee/catalog/types";
import { AdminCatalogApiError } from "@/features/employee/catalog/types";

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`/api/admin/catalog${path}`, { cache: "no-store", credentials: "include", ...init, headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID(), ...(init.headers ?? {}) } });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json() : {};
  if (!response.ok) throw new AdminCatalogApiError(response.status, payload);
  return payload as T;
}

function productQuery(params?: AdminProductListParams): string {
  if (!params) return "";
  const search = new URLSearchParams();
  if (params.q?.trim()) search.set("q", params.q.trim());
  if (params.status && params.status !== "ALL") search.set("status", params.status);
  if (params.page !== undefined) search.set("page", String(params.page));
  if (params.pageSize !== undefined) search.set("pageSize", String(params.pageSize));
  if (params.categoryId) search.set("categoryId", params.categoryId);
  if (params.foodComplete !== undefined) search.set("foodComplete", String(params.foodComplete));
  const query = search.toString();
  return query ? `?${query}` : "";
}

function unwrapData<T>(value: unknown): T {
  if (value && typeof value === "object" && "data" in value) {
    return (value as { data: T }).data;
  }
  return value as T;
}

export const adminCatalogService = {
  products(params?: AdminProductListParams) { return request<AdminProductList>(`/products${productQuery(params)}`); },
  product(productId: string) { return request<AdminProductDetail>(`/products/${encodeURIComponent(productId)}`); },
  createProduct(input: ProductWriteInput) { return request<unknown>("/products", { method: "POST", body: JSON.stringify(input) }); },
  updateProduct(productId: string, input: Partial<ProductWriteInput> & { expectedVersion?: number }) { return request<unknown>(`/products/${encodeURIComponent(productId)}`, { method: "PATCH", body: JSON.stringify(input) }); },
  transitionProduct(productId: string, transition: ProductTransitionAction, expectedVersion: number) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/transition`, { method: "POST", body: JSON.stringify({ transition, expectedVersion }) });
  },
  addProductImage(productId: string, input: { objectKey: string; altText?: string; role?: string; position?: number }) { return request<unknown>(`/products/${encodeURIComponent(productId)}/images`, { method: "POST", body: JSON.stringify(input) }); },
  archiveProduct(productId: string, expectedVersion: number) { return request<unknown>(`/products/${encodeURIComponent(productId)}/transition`, { method: "POST", body: JSON.stringify({ transition: "ARCHIVE", expectedVersion }) }); },
  addSku(productId: string, input: SkuCreateInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/skus`, { method: "POST", body: JSON.stringify(input) });
  },
  patchSku(productId: string, skuId: string, input: SkuPatchInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}`, { method: "PATCH", body: JSON.stringify(input) });
  },
  async getSku(productId: string, skuId: string): Promise<AdminProductVariantDetail> {
    const payload = await request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}`);
    return unwrapData<AdminProductVariantDetail>(payload);
  },
  async listPrices(productId: string, skuId: string): Promise<AdminPriceRecord[]> {
    const payload = await request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}/prices`);
    const data = unwrapData<AdminPriceRecord[]>(payload);
    return Array.isArray(data) ? data : [];
  },
  updatePrices(productId: string, skuId: string, input: PriceUpdateInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}/prices`, { method: "PUT", body: JSON.stringify(input) });
  },
  schedulePrice(productId: string, skuId: string, input: PriceScheduleInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}/prices`, { method: "POST", body: JSON.stringify(input) });
  },
  deleteScheduledPrice(productId: string, skuId: string, priceId: string) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/skus/${encodeURIComponent(skuId)}/prices/${encodeURIComponent(priceId)}`, { method: "DELETE" });
  },
  patchProductImage(productId: string, imageId: string, input: ProductImagePatchInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/images/${encodeURIComponent(imageId)}`, { method: "PATCH", body: JSON.stringify(input) });
  },
  deleteProductImage(productId: string, imageId: string) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/images/${encodeURIComponent(imageId)}`, { method: "DELETE" });
  },
  reviewProductImage(productId: string, imageId: string, input: ProductImageReviewInput) {
    return request<unknown>(`/products/${encodeURIComponent(productId)}/images/${encodeURIComponent(imageId)}/review`, { method: "POST", body: JSON.stringify(input) });
  },
  stockProjections(params?: { q?: string; linked?: boolean; page?: number; pageSize?: number }) {
    const search = new URLSearchParams();
    if (params?.q?.trim()) search.set("q", params.q.trim());
    if (params?.linked !== undefined) search.set("linked", String(params.linked));
    if (params?.page !== undefined) search.set("page", String(params.page));
    if (params?.pageSize !== undefined) search.set("pageSize", String(params.pageSize));
    const query = search.toString();
    return request<StockProjectionPage>(`/stock-projections${query ? `?${query}` : ""}`);
  },
  categories() { return request<AdminCategoryList>("/categories"); },
  createCategory(input: CategoryWriteInput) { return request<unknown>("/categories", { method: "POST", body: JSON.stringify(input) }); },
  updateCategory(categoryId: string, input: CategoryWriteInput) { return request<unknown>(`/categories/${encodeURIComponent(categoryId)}`, { method: "PUT", body: JSON.stringify(input) }); },
  deleteCategory(categoryId: string) { return request<unknown>(`/categories/${encodeURIComponent(categoryId)}`, { method: "DELETE" }); }
};
