import { NextRequest, NextResponse } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { applyTrustedSessionCookie, getTrustedAccessToken } from "@/lib/auth/server-credential";
import { usesIdentityBff } from "@/lib/auth/oidc-config";
import type { AdminProductDetail, AdminProductList, AdminProductSku, AdminProductSummary, ProductSaleStatus, SkuSaleStatus } from "@/features/employee/catalog/types";
import { parseAdminCatalogPath } from "@/features/employee/catalog/validation";

interface UpstreamError { code?: string; message?: string; errors?: Array<{ field: string; message: string }> }
class UpstreamHttpError extends Error { constructor(readonly status: number, readonly body: UpstreamError = {}) { super(body.message || `Admin catalog upstream returned ${status}`); } }
const record = (value: unknown): value is Record<string, unknown> => Boolean(value) && typeof value === "object" && !Array.isArray(value);
const string = (value: unknown, fallback = "") => typeof value === "string" ? value : fallback;
const number = (value: unknown, fallback = 0) => typeof value === "number" && Number.isFinite(value) ? value : fallback;
const array = (value: unknown): unknown[] => Array.isArray(value) ? value : [];
const date = (value: unknown) => { const raw = string(value); return raw && !Number.isNaN(Date.parse(raw)) ? raw : new Date().toISOString(); };
const PRODUCT_STATUSES = new Set<ProductSaleStatus>(["ON_SALE", "PAUSED", "DISCONTINUED"]);
const SKU_STATUSES = new Set<SkuSaleStatus>(["ON_SALE", "PAUSED", "DISCONTINUED"]);

function responseError(code: string, message: string, status: number, errors: Array<{ field: string; message: string }> = []) {
  return NextResponse.json({ code, message, errors, requestId: `BFF-ADMIN-CATALOG-${code}` }, { status });
}
function baseUrl() {
  // OIDC mode: the catalog admin API sits behind the same gateway base as
  // identity (IDENTITY_UPSTREAM_URL ends in /api/v1); catalog authorizes
  // the staff JWT itself via its permission_grants claim.
  if (!usesIdentityBff()) return (process.env.IDENTITY_UPSTREAM_URL ?? "").replace(/\/$/u, "");
  return (process.env.ADMIN_API_UPSTREAM_URL ?? "http://127.0.0.1:4030/api/v1").replace(/\/$/u, "");
}
function mockProfile() { return process.env.NODE_ENV === "production" ? "" : process.env.ADMIN_MOCK_PROFILE ?? process.env.ADMIN_MOCK_ROLE ?? "SALES_MANAGER"; }
function headers(request: NextRequest) {
  const result = new Headers({ Accept: "application/json" });
  if (!usesIdentityBff()) {
    const token = getTrustedAccessToken(request);
    if (token) result.set("Authorization", `Bearer ${token}`);
    return result;
  }
  applyTrustedSessionCookie(result, request);
  const profile = mockProfile();
  if (profile) result.set("X-Admin-Profile", profile);
  return result;
}
interface UpstreamInit { method?: string; body?: string }
async function upstream(request: NextRequest, path: string, init: UpstreamInit = {}) {
  const requestHeaders = headers(request);
  if (init.body !== undefined) requestHeaders.set("Content-Type", "application/json");
  const idempotencyKey = request.headers.get("idempotency-key");
  if (idempotencyKey) requestHeaders.set("Idempotency-Key", idempotencyKey);
  const response = await fetch(`${baseUrl()}/${path}`, {
    method: init.method ?? "GET",
    headers: requestHeaders,
    body: init.body,
    cache: "no-store",
    redirect: "manual"
  });
  const payload: unknown = (response.headers.get("content-type") ?? "").includes("application/json") ? await response.json() : {};
  if (!response.ok) throw new UpstreamHttpError(response.status, record(payload) ? payload : {});
  return record(payload) ? payload : {};
}
async function session(request: NextRequest) { return requireEmployeeSession(request); }
const READ_PERMISSIONS = ["PRODUCT_VIEW", "CATALOG_VIEW"] as const;
const WRITE_PERMISSIONS = ["PRODUCT_MANAGE", "CATALOG_MANAGE"] as const;
function allowed(currentSession: Awaited<ReturnType<typeof session>>, permissions: readonly string[]) {
  return currentSession.roles.includes("ADMIN") || permissions.some((permission) => (currentSession.permissions as readonly string[]).includes(permission));
}
function allowedMethods(segments: string[]): string[] {
  if (segments.length === 1 && segments[0] === "transition") return ["POST"];
  if (segments.length === 1 && segments[0] === "skus") return ["POST"];
  if (segments.length === 2 && segments[0] === "skus") return ["GET", "PATCH"];
  if (segments.length === 3 && segments[0] === "skus" && segments[2] === "prices") return ["GET", "PUT", "POST"];
  if (segments.length === 4 && segments[0] === "skus" && segments[2] === "prices") return ["DELETE"];
  if (segments.length === 1 && segments[0] === "images") return ["POST"];
  if (segments.length === 2 && segments[0] === "images") return ["PATCH", "DELETE"];
  if (segments.length === 3 && segments[0] === "images" && segments[2] === "review") return ["POST"];
  return [];
}
function forwardQuery(request: NextRequest): string {
  const source = request.nextUrl.searchParams;
  const target = new URLSearchParams();
  for (const key of ["q", "status", "page", "pageSize", "categoryId", "foodComplete"]) {
    const value = source.get(key);
    if (value !== null) target.set(key, value);
  }
  const query = target.toString();
  return query ? `?${query}` : "";
}
function forwardStockQuery(request: NextRequest): string {
  const source = request.nextUrl.searchParams;
  const target = new URLSearchParams();
  for (const key of ["q", "linked", "page", "pageSize"]) {
    const value = source.get(key);
    if (value !== null) target.set(key, value);
  }
  const query = target.toString();
  return query ? `?${query}` : "";
}
function productStatus(value: unknown): ProductSaleStatus { const status = string(value) as ProductSaleStatus; return PRODUCT_STATUSES.has(status) ? status : "DISCONTINUED"; }
function skuStatus(value: unknown): SkuSaleStatus { const status = string(value) as SkuSaleStatus; return SKU_STATUSES.has(status) ? status : "DISCONTINUED"; }
function mapSummary(value: unknown): AdminProductSummary {
  const item = record(value) ? value : {};
  return { productId: string(item.productId), name: string(item.name), categoryId: string(item.categoryId), categoryName: string(item.categoryName), saleStatus: productStatus(item.saleStatus), saleStatusLabel: string(item.saleStatusLabel), skuCount: Math.max(0, number(item.skuCount)), onSaleSkuCount: Math.max(0, number(item.onSaleSkuCount)), basePriceFromVnd: typeof item.basePriceFromVnd === "number" && Number.isFinite(item.basePriceFromVnd) ? Math.max(0, item.basePriceFromVnd) : null, foodInformationComplete: item.foodInformationComplete === true, updatedAt: date(item.updatedAt), revision: Math.max(1, number(item.revision, 1)), coverImageUrl: typeof item.coverImageUrl === "string" ? item.coverImageUrl : null, coverImageAlt: string(item.coverImageAlt, string(item.name)) };
}
function mapList(data: Record<string, unknown>): AdminProductList {
  const payload = record(data.data) ? data.data : data;
  const items = array(payload.items).map(mapSummary).filter((item) => item.productId);
  const statusCounts = array(payload.statusCounts).map((value) => { const item = record(value) ? value : {}; const raw = string(item.status) as "ALL" | ProductSaleStatus; return { status: raw === "ALL" || PRODUCT_STATUSES.has(raw as ProductSaleStatus) ? raw : "ALL", label: string(item.label), count: Math.max(0, number(item.count)) }; });
  for (const status of PRODUCT_STATUSES) if (!statusCounts.some((item) => item.status === status)) statusCounts.push({ status, label: status, count: items.filter((item) => item.saleStatus === status).length });
  const categories = array(payload.categories).map((value) => { const item = record(value) ? value : {}; return { categoryId: string(item.categoryId), categoryName: string(item.categoryName) }; }).filter((item) => item.categoryId);
  const statusTotal = statusCounts.filter((item) => item.status !== "ALL").reduce((sum, item) => sum + item.count, 0);
  return { items, statusCounts, categories, calculatedAt: date(payload.calculatedAt), page: typeof payload.page === "number" && Number.isFinite(payload.page) ? Math.max(1, payload.page) : 1, pageSize: typeof payload.pageSize === "number" && Number.isFinite(payload.pageSize) ? Math.max(0, payload.pageSize) : items.length, total: typeof payload.total === "number" && Number.isFinite(payload.total) ? Math.max(0, payload.total) : statusTotal || items.length };
}
function mapStockProjections(data: Record<string, unknown>) {
  const payload = record(data.data) ? data.data : data;
  const items = array(payload.items).map((value) => { const item = record(value) ? value : {}; return { skuCode: string(item.skuCode), sellableQuantity: Math.max(0, number(item.sellableQuantity)), inventoryVersion: typeof item.inventoryVersion === "number" && Number.isFinite(item.inventoryVersion) ? item.inventoryVersion : undefined, sourceUpdatedAt: typeof item.sourceUpdatedAt === "string" ? item.sourceUpdatedAt : null, syncedAt: typeof item.syncedAt === "string" ? item.syncedAt : null, linkedVariantCount: Math.max(0, number(item.linkedVariantCount)) }; }).filter((item) => item.skuCode);
  return { items, page: typeof payload.page === "number" && Number.isFinite(payload.page) ? Math.max(1, payload.page) : 1, pageSize: typeof payload.pageSize === "number" && Number.isFinite(payload.pageSize) ? Math.max(0, payload.pageSize) : items.length, total: typeof payload.total === "number" && Number.isFinite(payload.total) ? Math.max(0, payload.total) : items.length };
}
const PRODUCT_PAGE_SIZE = 100;
const PRODUCT_MAX_PAGES = 100;
async function productList(request: NextRequest): Promise<AdminProductList> {
  const source = request.nextUrl.searchParams;
  // Explicit pagination keeps the upstream page as-is. Without it the admin
  // workspace filters/searches client-side and its summary cards count
  // data.items, so it must receive every product: the upstream default page
  // is only 20 while statusCounts covers the whole catalogue (47 on sale),
  // which made the cards show 20 against a 47 tab.
  if (source.has("page") || source.has("pageSize")) {
    return mapList(await upstream(request, `admin/catalog/products${forwardQuery(request)}`));
  }
  const base = new URLSearchParams();
  for (const key of ["q", "status", "categoryId", "foodComplete"]) {
    const value = source.get(key);
    if (value !== null) base.set(key, value);
  }
  const fetchPage = async (page: number) => {
    const params = new URLSearchParams(base);
    params.set("page", String(page));
    params.set("pageSize", String(PRODUCT_PAGE_SIZE));
    return mapList(await upstream(request, `admin/catalog/products?${params.toString()}`));
  };
  const first = await fetchPage(1);
  const statusFilter = source.get("status");
  const total = statusFilter
    ? first.statusCounts.find((item) => item.status === statusFilter)?.count ?? first.items.length
    : first.statusCounts.filter((item) => item.status !== "ALL").reduce((sum, item) => sum + item.count, 0) || first.items.length;
  const items = [...first.items];
  const seen = new Set(items.map((item) => item.productId));
  let page = 1;
  let lastPageSize = first.items.length;
  while (items.length < total && lastPageSize === PRODUCT_PAGE_SIZE && page < PRODUCT_MAX_PAGES) {
    page += 1;
    const next = await fetchPage(page);
    lastPageSize = next.items.length;
    for (const item of next.items) {
      if (!seen.has(item.productId)) { seen.add(item.productId); items.push(item); }
    }
    if (next.items.length === 0) break;
  }
  return { ...first, items };
}
function mapSku(value: unknown): AdminProductSku {
  const item = record(value) ? value : {};
  return { skuId: string(item.skuId), skuCode: string(item.skuCode), inventorySkuCode: typeof item.inventorySkuCode === "string" && item.inventorySkuCode ? item.inventorySkuCode : null, label: string(item.label), weightGrams: typeof item.weightGrams === "number" && Number.isFinite(item.weightGrams) ? Math.max(0, item.weightGrams) : null, flavor: typeof item.flavor === "string" ? item.flavor : null, packageType: string(item.packageType), basePriceVnd: Math.max(0, number(item.basePriceVnd)), currency: "VND", saleStatus: skuStatus(item.saleStatus), saleStatusLabel: string(item.saleStatusLabel), updatedAt: date(item.updatedAt), revision: Math.max(1, number(item.revision, 1)) };
}
function mapDetail(data: Record<string, unknown>): AdminProductDetail {
  const payload = record(data.data) ? data.data : data;
  const summary = mapSummary(payload);
  const food = record(payload.foodInformation) ? payload.foodInformation : null;
  return { ...summary, approvalStatus: string(payload.approvalStatus), listingStatus: string(payload.listingStatus), slug: string(payload.slug), description: string(payload.description), ocopStar: typeof payload.ocopStar === "number" ? payload.ocopStar : null, ocopCertificateNo: string(payload.ocopCertificateNo), story: string(payload.story), images: array(payload.images).map((value) => { const img = record(value) ? value : {}; return { imageId: string(img.imageId), url: typeof img.url === "string" ? img.url : null, altText: string(img.altText), role: string(img.role), position: number(img.position), mediaStatus: string(img.mediaStatus), scanStatus: string(img.scanStatus), revision: Math.max(1, number(typeof img.revision === "number" ? img.revision : img.version, 1)) }; }).filter((img) => img.imageId), shortDescription: string(payload.shortDescription), longDescription: string(payload.longDescription), coverImageUrl: typeof payload.coverImageUrl === "string" ? payload.coverImageUrl : null, coverImageAlt: string(payload.coverImageAlt, summary.name), foodInformation: food ? { ingredients: string(food.ingredients), allergenStatement: typeof food.allergenStatement === "string" ? food.allergenStatement : null, storageInstructions: string(food.storageInstructions), manufacturingDatePolicy: string(food.manufacturingDatePolicy), shelfLifeDescription: string(food.shelfLifeDescription) } : null, skus: array(payload.skus).map(mapSku).filter((item) => item.skuId) };
}

export async function handleAdminCatalog(request: NextRequest, path: string[]) {
  const route = parseAdminCatalogPath(path);
  if (route.kind === "invalid") return responseError("NOT_FOUND", "Admin catalog route không tồn tại.", 404);
  const method = request.method.toUpperCase();
  if (!["GET", "POST", "PUT", "PATCH", "DELETE"].includes(method)) return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
  try {
    const currentSession = await session(request);
    const isWrite = method !== "GET";
    if (!allowed(currentSession, isWrite ? WRITE_PERMISSIONS : READ_PERMISSIONS)) {
      return responseError("PERMISSION_FORBIDDEN", isWrite ? "Nhân viên không có quyền cập nhật danh mục sản phẩm." : "Nhân viên không có quyền xem danh mục sản phẩm.", 403);
    }
    if (route.kind === "product-list") {
      if (method === "GET") return NextResponse.json(await productList(request));
      if (method === "POST") { const body = await request.text(); return NextResponse.json(await upstream(request, "admin/catalog/products", { method, body: body || undefined })); }
      return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
    }
    if (route.kind === "category-list") {
      if (method === "GET") { const data = await upstream(request, "admin/catalog/categories?format=flat"); const payload = record(data.data) ? data.data : data; const items = array(payload.categories).map((value) => { const item = record(value) ? value : {}; return { categoryId: string(item.categoryId), parentId: typeof item.parentId === "string" ? item.parentId : null, name: string(item.name), slug: string(item.slug), description: string(item.description), imageUrl: typeof item.imageUrl === "string" ? item.imageUrl : null, position: number(item.position), isActive: item.isActive !== false, productCount: number(item.productCount), version: number(item.version), updatedAt: date(item.updatedAt) }; }).filter((item) => item.categoryId); return NextResponse.json({ items }); }
      if (method === "POST") { const body = await request.text(); return NextResponse.json(await upstream(request, "admin/catalog/categories", { method, body: body || undefined })); }
      return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
    }
    if (route.kind === "category-detail") {
      if (!["GET", "PUT", "PATCH", "DELETE"].includes(method)) return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
      const categoryPath = `admin/catalog/categories/${encodeURIComponent(route.categoryId)}`;
      if (method === "GET" || method === "DELETE") return NextResponse.json(await upstream(request, categoryPath, { method }));
      const body = await request.text(); return NextResponse.json(await upstream(request, categoryPath, { method, body: body || undefined }));
    }
    if (route.kind === "stock-projections") {
      if (method !== "GET") return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
      return NextResponse.json(mapStockProjections(await upstream(request, `admin/catalog/stock-projections${forwardStockQuery(request)}`)));
    }
    const productPath = `admin/catalog/products/${encodeURIComponent(route.productId)}`;
    if (route.kind === "product-detail") {
      if (method === "GET") return NextResponse.json(mapDetail(await upstream(request, productPath)));
      if (method === "PATCH" || method === "PUT") { const body = await request.text(); return NextResponse.json(await upstream(request, productPath, { method, body: body || undefined })); }
      return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
    }
    const methods = allowedMethods(route.segments);
    if (!methods.includes(method)) return responseError("METHOD_NOT_ALLOWED", "Method không được hỗ trợ.", 405);
    const upstreamPath = `${productPath}/${route.segments.map((segment) => encodeURIComponent(segment)).join("/")}`;
    if (method === "GET") return NextResponse.json(await upstream(request, upstreamPath));
    const body = await request.text();
    return NextResponse.json(await upstream(request, upstreamPath, { method, body: body || undefined }));
  } catch (cause) { if (cause instanceof EmployeeAuthorizationError) return responseError(cause.code, cause.message, cause.status);
    if (cause instanceof UpstreamHttpError) return responseError(cause.body.code || "ADMIN_CATALOG_ERROR", cause.body.message || "Không thể xử lý yêu cầu danh mục sản phẩm.", cause.status >= 400 && cause.status <= 599 ? cause.status : 500, cause.body.errors ?? []);
    return responseError("ADMIN_CATALOG_UPSTREAM_UNAVAILABLE", "Không thể kết nối dịch vụ danh mục sản phẩm nội bộ.", 503);
  }
}
