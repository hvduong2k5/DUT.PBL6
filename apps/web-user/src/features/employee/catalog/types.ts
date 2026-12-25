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
}

export interface AdminProductSku {
  skuId: string;
  skuCode: string;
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

export interface AdminProductImage { imageId: string; url: string | null; altText: string; role: string; position: number; }
export interface AdminProductDetail extends AdminProductSummary {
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
