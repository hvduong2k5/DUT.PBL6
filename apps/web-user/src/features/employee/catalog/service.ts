import type { AdminProductDetail, AdminProductList } from "@/features/employee/catalog/types";
import { AdminCatalogApiError } from "@/features/employee/catalog/types";

async function request<T>(path: string): Promise<T> {
  const response = await fetch(`/api/admin/catalog${path}`, { cache: "no-store", credentials: "include" });
  const payload = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json() : {};
  if (!response.ok) throw new AdminCatalogApiError(response.status, payload);
  return payload as T;
}

export const adminCatalogService = {
  async products(): Promise<AdminProductList> {
    // The local category and food-information filters must include later pages.
    const size = 50;
    const fetchPage = (page: number) => request<AdminProductList>(`/products?page=${page}&pageSize=${size}`);
    const first = await fetchPage(1);
    const items = new Map(first.items.map((item) => [item.productId, item]));
    let current = first;
    for (let page = 2; current.items.length === size; page++) {
      if (page > 100) throw new AdminCatalogApiError(503, { message: "Danh mục quá lớn để tải đầy đủ." });
      current = await fetchPage(page);
      const before = items.size;
      for (const item of current.items) items.set(item.productId, item);
      if (current.items.length && items.size === before) throw new AdminCatalogApiError(503, { message: "Dữ liệu phân trang bị lặp. Hãy tải lại." });
    }
    return { ...first, items: [...items.values()], statusCounts: [
      { status: "ALL", label: "Tất cả", count: items.size },
      ...first.statusCounts.filter((entry) => entry.status !== "ALL"),
    ] };
  },
  product(productId: string) { return request<AdminProductDetail>(`/products/${encodeURIComponent(productId)}`); }
};
