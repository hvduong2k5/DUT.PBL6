export type CouponDiscountType = "FIXED_AMOUNT" | "PERCENTAGE" | "FREE_SHIPPING";
export type CouponStatus = "DRAFT" | "SCHEDULED" | "ACTIVE" | "PAUSED" | "ENDED";

export interface AdminCoupon {
  id: string;
  code: string;
  discountType: CouponDiscountType;
  discountValue: number;
  maxDiscountAmount: number | null;
  minimumOrderAmount: number;
  maxRedemptions: number | null;
  maxRedemptionsPerCustomer: number | null;
  startsAt: string;
  endsAt: string;
  status: CouponStatus;
  createdAt: string;
  updatedAt: string;
}

export interface CouponListResult {
  items: AdminCoupon[];
  limit: number;
  offset: number;
}

export interface CouponInput {
  code: string;
  discountType: CouponDiscountType;
  discountValue: number;
  maxDiscountAmount: number | null;
  minimumOrderAmount: number;
  maxRedemptions: number | null;
  maxRedemptionsPerCustomer: number | null;
  startsAt: string;
  endsAt: string;
}

export class CouponApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly requestId?: string
  ) {
    super(message);
    this.name = "CouponApiError";
  }
}

export const COUPON_STATUS_LABELS: Record<CouponStatus, string> = {
  DRAFT: "Bản nháp",
  SCHEDULED: "Đã lên lịch",
  ACTIVE: "Đang áp dụng",
  PAUSED: "Đã tạm dừng",
  ENDED: "Đã kết thúc"
};

export const COUPON_DISCOUNT_LABELS: Record<CouponDiscountType, string> = {
  FIXED_AMOUNT: "Giảm số tiền cố định",
  PERCENTAGE: "Giảm theo phần trăm",
  FREE_SHIPPING: "Miễn phí vận chuyển"
};
