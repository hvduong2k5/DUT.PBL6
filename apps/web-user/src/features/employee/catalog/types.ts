export type ProductSaleStatus = "ON_SALE" | "PAUSED" | "DISCONTINUED";
export type SkuSaleStatus = "ON_SALE" | "PAUSED" | "DISCONTINUED";

export interface AdminProductSummary {
  productId: string;
  name: string;
  categoryId: string;
  categoryName: string;
  saleStatus: ProductSaleStatus;
  saleStatusLabel: string;
  skuCount: number;
  onSaleSkuCount: number;
  basePriceFromVnd: number | null;
  foodInformationComplete: boolean;
  updatedAt: string;
  revision: number;
  coverImageUrl: string | null;
  coverImageAlt: string;
}

export interface AdminProductList {
  items: AdminProductSummary[];
  statusCounts: Array<{ status: "ALL" | ProductSaleStatus; label: string; count: number }>;
  categories: Array<{ categoryId: string; categoryName: string }>;
  calculatedAt: string;
  page: number;
  pageSize: number;
  total: number;
}

export interface AdminProductListParams {
  q?: string;
  status?: "ALL" | ProductSaleStatus | string;
  page?: number;
  pageSize?: number;
  categoryId?: string;
  foodComplete?: boolean;
}

export interface AdminProductSku {
  skuId: string;
  skuCode: string;
  inventorySkuCode: string | null;
  label: string;
  weightGrams: number | null;
  flavor: string | null;
  packageType: string;
  basePriceVnd: number;
  currency: "VND";
  saleStatus: SkuSaleStatus;
  saleStatusLabel: string;
  updatedAt: string;
  revision: number;
}

export interface AdminProductImage { imageId: string; url: string | null; altText: string; role: string; position: number; mediaStatus: string; scanStatus: string; revision: number; }
export interface AdminProductDetail extends AdminProductSummary {
  approvalStatus: string;
  listingStatus: string;
  slug: string; description: string; ocopStar: number | null; ocopCertificateNo: string; story: string;
  images: AdminProductImage[];
  shortDescription: string;
  longDescription: string;
  coverImageUrl: string | null;
  coverImageAlt: string;
  foodInformation: null | {
    ingredients: string;
    allergenStatement: string | null;
    storageInstructions: string;
    manufacturingDatePolicy: string;
    shelfLifeDescription: string;
  };
  skus: AdminProductSku[];
}

interface CatalogErrorBody { code?: string; message?: string; errors?: Array<{ field: string; message: string }> }
export class AdminCatalogApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly errors: Array<{ field: string; message: string }>;
  constructor(status: number, body: CatalogErrorBody) {
    super(body.message || "Không thể xử lý yêu cầu danh mục sản phẩm.");
    this.name = "AdminCatalogApiError";
    this.status = status;
    this.code = body.code || "UNKNOWN_ERROR";
    this.errors = body.errors ?? [];
  }
}

export interface AdminCategory { categoryId: string; parentId: string | null; name: string; slug: string; description: string; imageUrl: string | null; position: number; isActive: boolean; productCount: number; version: number; updatedAt: string; }
export interface AdminCategoryList { items: AdminCategory[]; }
export interface ProductWriteInput { categoryId: string; name: string; slug?: string; description?: string; ingredients?: string; storageGuide?: string; ocopStar?: number; ocopCertificateNo?: string; story?: string; }
export interface CategoryWriteInput { name: string; slug: string; parentId?: string; description?: string; imageUrl?: string; position?: number; isActive?: boolean; expectedVersion?: number; }

export type ProductTransitionAction = "SUBMIT_FOR_REVIEW" | "APPROVE" | "REJECT" | "SUSPEND" | "ARCHIVE";

export interface SkuCreateInput {
  skuCode: string;
  inventorySkuCode?: string;
  variantName: string;
  weightValue: number;
  weightUnit?: "GRAM" | "KILOGRAM";
  flavor?: string;
  packagingType: string;
  shelfLifeDays?: number;
  basePriceUnits: number;
}

export interface SkuPatchInput {
  inventorySkuCode?: string;
  variantName?: string;
  weightValue?: number;
  weightUnit?: "GRAM" | "KILOGRAM";
  flavor?: string;
  packagingType?: string;
  shelfLifeDays?: number;
  saleStatus?: SkuSaleStatus | "ACTIVE" | "SUSPENDED" | "ARCHIVED";
  expectedVersion: number;
}

export interface AdminPriceRecord {
  priceId: string;
  channel: string;
  currencyCode: string;
  amountUnits: number;
  amountNanos: number;
  status: string;
  effectiveFrom: string | null;
  effectiveTo: string | null;
  revision: number;
}

export interface PriceUpdateInput {
  expectedVariantVersion?: number;
  prices: Array<{
    channel: string;
    amountUnits: number;
    amountNanos?: number;
    currencyCode?: string;
    effectiveFrom?: string;
    effectiveTo?: string;
  }>;
}

export interface PriceScheduleInput {
  channel: string;
  amountUnits: number;
  amountNanos?: number;
  currencyCode?: string;
  effectiveFrom: string;
  effectiveTo?: string;
}

export interface StockProjectionItem {
  skuCode: string;
  sellableQuantity: number;
  inventoryVersion?: number;
  sourceUpdatedAt?: string | null;
  syncedAt: string | null;
  linkedVariantCount: number;
}

export interface StockProjectionPage {
  items: StockProjectionItem[];
  page: number;
  pageSize: number;
  total: number;
}

export interface ProductImagePatchInput {
  altText?: string;
  role?: string;
  position?: number;
  expectedVersion: number;
}

export interface ProductImageReviewInput {
  decision: "APPROVED" | "REJECTED";
  reason?: string;
  expectedVersion: number;
}

export interface AdminProductVariantDetail {
  variantId: string;
  productId: string;
  skuCode: string;
  name: string;
  weightValue: number | null;
  weightUnit: string | null;
  flavor: string | null;
  packagingType: string | null;
  shelfLifeDays: number | null;
  channel: string | null;
  listingStatus: string | null;
  stockStatus: string | null;
  stockAvailable: number | null;
  price: { currencyCode: string; units: number; nanos: number } | null;
  priceVersion: number | null;
}
