import type { AdminCategoryList, AdminProductDetail, AdminProductList, CategoryWriteInput, ProductWriteInput } from "@/features/employee/catalog/types";
import { AdminCatalogApiError } from "@/features/employee/catalog/types";

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`/api/admin/catalog${path}`, { cache: "no-store", credentials: "include", ...init, headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID(), ...(init.headers ?? {}) } });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json() : {};
  if (!response.ok) throw new AdminCatalogApiError(response.status, payload);
  return payload as T;
}

export const adminCatalogService = {
  products() { return request<AdminProductList>("/products"); },
  product(productId: string) { return request<AdminProductDetail>(`/products/${encodeURIComponent(productId)}`); },
  createProduct(input: ProductWriteInput) { return request<unknown>("/products", { method: "POST", body: JSON.stringify(input) }); },
  updateProduct(productId: string, input: Partial<ProductWriteInput> & { expectedVersion?: number }) { return request<unknown>(`/products/${encodeURIComponent(productId)}`, { method: "PATCH", body: JSON.stringify(input) }); },
  addProductImage(productId: string, input: { objectKey: string; altText?: string; role?: string; position?: number }) { return request<unknown>(`/products/${encodeURIComponent(productId)}/images`, { method: "POST", body: JSON.stringify(input) }); },
  archiveProduct(productId: string, expectedVersion: number) { return request<unknown>(`/products/${encodeURIComponent(productId)}/transition`, { method: "POST", body: JSON.stringify({ transition: "ARCHIVE", expectedVersion }) }); },
  categories() { return request<AdminCategoryList>("/categories"); },
  createCategory(input: CategoryWriteInput) { return request<unknown>("/categories", { method: "POST", body: JSON.stringify(input) }); },
  updateCategory(categoryId: string, input: CategoryWriteInput) { return request<unknown>(`/categories/${encodeURIComponent(categoryId)}`, { method: "PUT", body: JSON.stringify(input) }); },
  deleteCategory(categoryId: string) { return request<unknown>(`/categories/${encodeURIComponent(categoryId)}`, { method: "DELETE" }); }
};
