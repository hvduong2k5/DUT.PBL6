import { NextRequest } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { GatewayAdminError, gatewayAdminFailure, gatewayAdminFetch, jsonNoStore } from "@/features/employee/shared/gateway-admin";
import { hasGlobalPermission } from "@/features/employee/shared/permissions";
import { hasTrustedOrigin } from "@/lib/auth/request-origin";
import { readBoundedText } from "@/lib/server/read-bounded-text";
import type { AdminCoupon, CouponDiscountType, CouponInput, CouponListResult, CouponStatus } from "@/features/employee/coupons/types";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/iu;
const CODE = /^[A-Z0-9_-]{3,64}$/u;
const DISCOUNT_TYPES: readonly CouponDiscountType[] = ["FIXED_AMOUNT", "PERCENTAGE", "FREE_SHIPPING"];
const STATUSES: readonly CouponStatus[] = ["DRAFT", "SCHEDULED", "ACTIVE", "PAUSED", "ENDED"];
const MAX_BODY_BYTES = 64 * 1024;

type CouponRoute =
  | { kind: "list" }
  | { kind: "create" }
  | { kind: "update"; couponId: string }
  | { kind: "publish"; couponId: string }
  | { kind: "pause"; couponId: string };

export function parseCouponRoute(method: string, segments: string[]): CouponRoute | undefined {
  if (segments.length === 0) {
    if (method === "GET") return { kind: "list" };
    if (method === "POST") return { kind: "create" };
    return undefined;
  }
  if (segments.length === 1 && UUID.test(segments[0])) {
    return method === "PUT" ? { kind: "update", couponId: segments[0] } : undefined;
  }
  if (segments.length === 2 && UUID.test(segments[0]) && method === "POST") {
    if (segments[1] === "publish") return { kind: "publish", couponId: segments[0] };
    if (segments[1] === "pause") return { kind: "pause", couponId: segments[0] };
  }
  return undefined;
}

function fail(status: number, code: string, message: string) {
  return jsonNoStore({ code, message, requestId: crypto.randomUUID() }, status);
}

function record(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : undefined;
}

function nonNegativeInteger(value: unknown): number | undefined {
  return Number.isSafeInteger(value) && Number(value) >= 0 ? Number(value) : undefined;
}

function nullablePositiveInteger(value: unknown): number | null | undefined {
  if (value === null || value === undefined) return null;
  return Number.isSafeInteger(value) && Number(value) > 0 ? Number(value) : undefined;
}

function timestamp(value: unknown): string | undefined {
  return typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : undefined;
}

export function projectCoupon(value: unknown): AdminCoupon | undefined {
  const source = record(value);
  if (!source) return undefined;
  const id = typeof source.id === "string" && UUID.test(source.id) ? source.id : undefined;
  const code = typeof source.code === "string" && CODE.test(source.code) ? source.code : undefined;
  const discountType = DISCOUNT_TYPES.includes(source.discount_type as CouponDiscountType)
    ? source.discount_type as CouponDiscountType : undefined;
  const discountValue = nonNegativeInteger(source.discount_value);
  const maxDiscountAmount = nullablePositiveInteger(source.max_discount_amount);
  const minimumOrderAmount = nonNegativeInteger(source.minimum_order_amount);
  const maxRedemptions = nullablePositiveInteger(source.max_redemptions);
  const maxRedemptionsPerCustomer = nullablePositiveInteger(source.max_redemptions_per_customer);
  const startsAt = timestamp(source.starts_at);
  const endsAt = timestamp(source.ends_at);
  const status = STATUSES.includes(source.status as CouponStatus) ? source.status as CouponStatus : undefined;
  const createdAt = timestamp(source.created_at);
  const updatedAt = timestamp(source.updated_at);
  if (!id || !code || !discountType || discountValue === undefined || maxDiscountAmount === undefined
    || minimumOrderAmount === undefined || maxRedemptions === undefined || maxRedemptionsPerCustomer === undefined
    || !startsAt || !endsAt || !status || !createdAt || !updatedAt) return undefined;
  return {
    id, code, discountType, discountValue, maxDiscountAmount, minimumOrderAmount,
    maxRedemptions, maxRedemptionsPerCustomer, startsAt, endsAt, status, createdAt, updatedAt
  };
}

function projectList(value: unknown, limit: number, offset: number): CouponListResult | undefined {
  const source = record(value);
  if (!source || !Array.isArray(source.items)) return undefined;
  const items: AdminCoupon[] = [];
  for (const row of source.items) {
    const item = projectCoupon(row);
    if (!item) return undefined;
    items.push(item);
  }
  return { items, limit, offset };
}

type InputResult = { ok: true; input: CouponInput } | { ok: false; message: string };

/** Mirrors promotion-service validateCouponInput so bad forms fail in the BFF. */
export function validateCouponInput(value: unknown): InputResult {
  const source = record(value);
  if (!source) return { ok: false, message: "Dữ liệu mã giảm giá không hợp lệ." };
  const allowed = new Set(["code", "discountType", "discountValue", "maxDiscountAmount", "minimumOrderAmount", "maxRedemptions", "maxRedemptionsPerCustomer", "startsAt", "endsAt"]);
  for (const key of Object.keys(source)) {
    if (!allowed.has(key)) return { ok: false, message: `Trường ${key} không được hỗ trợ.` };
  }
  const code = typeof source.code === "string" ? source.code.trim().toLocaleUpperCase("en") : "";
  if (!CODE.test(code)) return { ok: false, message: "Mã giảm giá phải gồm 3–64 ký tự A-Z, 0-9, _ hoặc -." };
  const discountType = DISCOUNT_TYPES.includes(source.discountType as CouponDiscountType)
    ? source.discountType as CouponDiscountType : undefined;
  if (!discountType) return { ok: false, message: "Loại giảm giá không hợp lệ." };
  const discountValue = nonNegativeInteger(source.discountValue);
  if (discountValue === undefined) return { ok: false, message: "Giá trị giảm phải là số nguyên không âm." };
  if (discountType === "FIXED_AMOUNT" && discountValue <= 0) return { ok: false, message: "Số tiền giảm phải lớn hơn 0." };
  if (discountType === "PERCENTAGE" && (discountValue < 1 || discountValue > 100)) return { ok: false, message: "Phần trăm giảm phải từ 1 đến 100." };
  if (discountType === "FREE_SHIPPING" && discountValue !== 0) return { ok: false, message: "Miễn phí vận chuyển không có giá trị giảm." };
  const maxDiscountAmount = nullablePositiveInteger(source.maxDiscountAmount);
  if (maxDiscountAmount === undefined) return { ok: false, message: "Mức giảm tối đa phải là số nguyên dương hoặc để trống." };
  const minimumOrderAmount = nonNegativeInteger(source.minimumOrderAmount);
  if (minimumOrderAmount === undefined) return { ok: false, message: "Giá trị đơn tối thiểu phải là số nguyên không âm." };
  const maxRedemptions = nullablePositiveInteger(source.maxRedemptions);
  if (maxRedemptions === undefined) return { ok: false, message: "Tổng lượt dùng phải là số nguyên dương hoặc để trống." };
  const maxRedemptionsPerCustomer = nullablePositiveInteger(source.maxRedemptionsPerCustomer);
  if (maxRedemptionsPerCustomer === undefined) return { ok: false, message: "Lượt dùng mỗi khách phải là số nguyên dương hoặc để trống." };
  if (maxRedemptions !== null && maxRedemptionsPerCustomer !== null && maxRedemptionsPerCustomer > maxRedemptions) {
    return { ok: false, message: "Lượt dùng mỗi khách không được vượt tổng lượt dùng." };
  }
  const startsAt = timestamp(source.startsAt);
  const endsAt = timestamp(source.endsAt);
  if (!startsAt || !endsAt) return { ok: false, message: "Thời gian bắt đầu và kết thúc phải hợp lệ." };
  if (Date.parse(endsAt) <= Date.parse(startsAt)) return { ok: false, message: "Thời gian kết thúc phải sau thời gian bắt đầu." };
  return {
    ok: true,
    input: {
      code, discountType, discountValue, maxDiscountAmount, minimumOrderAmount,
      maxRedemptions, maxRedemptionsPerCustomer,
      startsAt: new Date(startsAt).toISOString(), endsAt: new Date(endsAt).toISOString()
    }
  };
}

function upstreamBody(input: CouponInput) {
  return {
    code: input.code,
    discount_type: input.discountType,
    discount_value: input.discountValue,
    max_discount_amount: input.maxDiscountAmount,
    minimum_order_amount: input.minimumOrderAmount,
    max_redemptions: input.maxRedemptions,
    max_redemptions_per_customer: input.maxRedemptionsPerCustomer,
    starts_at: input.startsAt,
    ends_at: input.endsAt
  };
}

async function readJsonBody(request: NextRequest): Promise<unknown> {
  if ((request.headers.get("content-type") ?? "").split(";")[0].trim() !== "application/json") {
    throw new GatewayAdminError(415, "UNSUPPORTED_MEDIA_TYPE", "Yêu cầu phải gửi JSON.");
  }
  try {
    return JSON.parse(await readBoundedText(request.body, MAX_BODY_BYTES));
  } catch (cause) {
    if (cause instanceof RangeError) throw new GatewayAdminError(413, "PAYLOAD_TOO_LARGE", "Dữ liệu gửi lên quá lớn.");
    throw new GatewayAdminError(400, "INVALID_ARGUMENT", "Dữ liệu gửi lên không phải JSON hợp lệ.");
  }
}

function parsePagination(params: URLSearchParams): { limit: number; offset: number } | undefined {
  for (const key of new Set(params.keys())) {
    if (key !== "limit" && key !== "offset") return undefined;
    if (params.getAll(key).length !== 1) return undefined;
  }
  const rawLimit = params.get("limit");
  const rawOffset = params.get("offset");
  const limit = rawLimit === null ? 50 : /^[1-9][0-9]{0,2}$/u.test(rawLimit) ? Number(rawLimit) : NaN;
  const offset = rawOffset === null ? 0 : /^(0|[1-9][0-9]{0,8})$/u.test(rawOffset) ? Number(rawOffset) : NaN;
  if (!Number.isInteger(limit) || limit > 100 || !Number.isInteger(offset)) return undefined;
  return { limit, offset };
}

export async function handleCoupons(request: NextRequest, segments: string[]) {
  const route = parseCouponRoute(request.method, segments);
  if (!route) return fail(404, "NOT_FOUND", "Không có thao tác mã giảm giá này.");
  try {
    const session = await requireEmployeeSession(request);
    const mutation = route.kind !== "list";
    if (!hasGlobalPermission(session, mutation ? "PROMOTION_MANAGE" : "PROMOTION_VIEW")) {
      return fail(403, "PERMISSION_DENIED", mutation
        ? "Bạn cần quyền PROMOTION_MANAGE với phạm vi GLOBAL để thay đổi mã giảm giá."
        : "Bạn cần quyền PROMOTION_VIEW với phạm vi GLOBAL để xem mã giảm giá.");
    }
    if (mutation && !hasTrustedOrigin(request)) {
      return fail(403, "ORIGIN_NOT_ALLOWED", "Yêu cầu thay đổi mã giảm giá phải đến từ trang quản trị.");
    }

    if (route.kind === "list") {
      const page = parsePagination(request.nextUrl.searchParams);
      if (!page) return fail(400, "INVALID_PAGINATION", "Tham số limit phải từ 1 đến 100 và offset không âm.");
      const { payload } = await gatewayAdminFetch(request, `/admin/coupons?limit=${page.limit}&offset=${page.offset}`);
      const result = projectList(payload, page.limit, page.offset);
      return result ? jsonNoStore(result) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ khuyến mãi chưa hợp lệ.");
    }

    if (route.kind === "publish") {
      const { payload } = await gatewayAdminFetch(request, `/admin/coupons/${route.couponId}/publish`, { method: "POST" });
      const item = projectCoupon(payload);
      return item ? jsonNoStore({ item }) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ khuyến mãi chưa hợp lệ.");
    }

    const body = await readJsonBody(request);
    if (route.kind === "pause") {
      const source = record(body);
      const reason = typeof source?.reason === "string" ? source.reason.trim() : "";
      if (!source || Object.keys(source).some((key) => key !== "reason") || !reason || reason.length > 500) {
        return fail(400, "INVALID_ARGUMENT", "Lý do tạm dừng là bắt buộc và tối đa 500 ký tự.");
      }
      const { payload } = await gatewayAdminFetch(request, `/admin/coupons/${route.couponId}/pause`, {
        method: "POST", body: { reason }
      });
      const item = projectCoupon(payload);
      return item ? jsonNoStore({ item }) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ khuyến mãi chưa hợp lệ.");
    }

    const validated = validateCouponInput(body);
    if (!validated.ok) return fail(400, "INVALID_COUPON", validated.message);
    const { status, payload } = route.kind === "create"
      ? await gatewayAdminFetch(request, "/admin/coupons", { method: "POST", body: upstreamBody(validated.input) })
      : await gatewayAdminFetch(request, `/admin/coupons/${route.couponId}`, { method: "PUT", body: upstreamBody(validated.input) });
    const item = projectCoupon(payload);
    return item ? jsonNoStore({ item }, status) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ khuyến mãi chưa hợp lệ.");
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return fail(cause.status, cause.code, cause.message);
    return gatewayAdminFailure(cause, "Dịch vụ khuyến mãi đang gián đoạn; vui lòng thử lại sau.");
  }
}
