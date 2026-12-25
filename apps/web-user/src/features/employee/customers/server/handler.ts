import { NextRequest } from "next/server";
import { EmployeeAuthorizationError, requireEmployeeSession } from "@/features/employee/auth/server";
import { gatewayAdminFailure, gatewayAdminFetch, jsonNoStore } from "@/features/employee/shared/gateway-admin";
import { hasGlobalPermission } from "@/features/employee/shared/permissions";
import type { AdminCustomer, CustomerListResult, CustomerStatus } from "@/features/employee/customers/types";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/iu;
const STATUSES: readonly CustomerStatus[] = ["ACTIVE", "PENDING_VERIFICATION", "SUSPENDED", "DELETED"];

type CustomerRoute = { kind: "list" } | { kind: "detail"; customerId: string };

export function parseCustomerRoute(method: string, segments: string[]): CustomerRoute | undefined {
  if (method !== "GET") return undefined;
  if (segments.length === 0) return { kind: "list" };
  if (segments.length === 1 && UUID.test(segments[0])) return { kind: "detail", customerId: segments[0] };
  return undefined;
}

function fail(status: number, code: string, message: string) {
  return jsonNoStore({ code, message, requestId: crypto.randomUUID() }, status);
}

function record(value: unknown): Record<string, unknown> | undefined {
  return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : undefined;
}

function text(value: unknown, maxLength: number, allowEmpty = false): string | undefined {
  if (typeof value !== "string" || value.length > maxLength) return undefined;
  return allowEmpty || value.length > 0 ? value : undefined;
}

function timestamp(value: unknown): string | undefined {
  return typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : undefined;
}

export function projectCustomer(value: unknown): AdminCustomer | undefined {
  const source = record(value);
  if (!source) return undefined;
  const id = typeof source.id === "string" && UUID.test(source.id) ? source.id : undefined;
  const userId = typeof source.user_id === "string" && UUID.test(source.user_id) ? source.user_id : undefined;
  const fullName = text(source.full_name, 200);
  const phoneNumber = text(source.phone_number, 32, true);
  const email = text(source.email, 320, true);
  const gender = text(source.gender, 32, true);
  const status = STATUSES.includes(source.status as CustomerStatus) ? source.status as CustomerStatus : undefined;
  const createdAt = timestamp(source.created_at);
  const updatedAt = timestamp(source.updated_at);
  if (!id || !userId || fullName === undefined || phoneNumber === undefined || email === undefined
    || gender === undefined || !status || !createdAt || !updatedAt) return undefined;
  return { id, userId, fullName, phoneNumber, email, gender, status, createdAt, updatedAt };
}

function projectList(value: unknown, limit: number, offset: number): CustomerListResult | undefined {
  const source = record(value);
  if (!source || !Array.isArray(source.items)) return undefined;
  const total = Number.isSafeInteger(source.total) && Number(source.total) >= 0 ? Number(source.total) : undefined;
  if (total === undefined) return undefined;
  const items: AdminCustomer[] = [];
  for (const row of source.items) {
    const item = projectCustomer(row);
    if (!item) return undefined;
    items.push(item);
  }
  return { items, limit, offset, total };
}

interface CustomerQuery { q?: string; status?: CustomerStatus; limit: number; offset: number }

export function parseCustomerQuery(params: URLSearchParams): CustomerQuery | undefined {
  for (const key of new Set(params.keys())) {
    if (!["q", "status", "limit", "offset"].includes(key)) return undefined;
    if (params.getAll(key).length !== 1) return undefined;
  }
  const q = params.get("q")?.trim() || undefined;
  if (q && [...q].length > 100) return undefined;
  const rawStatus = params.get("status") || undefined;
  if (rawStatus && !STATUSES.includes(rawStatus as CustomerStatus)) return undefined;
  const rawLimit = params.get("limit");
  const rawOffset = params.get("offset");
  const limit = rawLimit === null ? 50 : /^[1-9][0-9]{0,2}$/u.test(rawLimit) ? Number(rawLimit) : NaN;
  const offset = rawOffset === null ? 0 : /^(0|[1-9][0-9]{0,8})$/u.test(rawOffset) ? Number(rawOffset) : NaN;
  if (!Number.isInteger(limit) || limit > 100 || !Number.isInteger(offset)) return undefined;
  return { ...(q ? { q } : {}), ...(rawStatus ? { status: rawStatus as CustomerStatus } : {}), limit, offset };
}

export async function handleCustomers(request: NextRequest, segments: string[]) {
  const route = parseCustomerRoute(request.method, segments);
  if (!route) return fail(404, "NOT_FOUND", "Không có thao tác khách hàng này.");
  try {
    const session = await requireEmployeeSession(request);
    if (!hasGlobalPermission(session, "CUSTOMER_PROFILE_VIEW")) {
      return fail(403, "PERMISSION_DENIED", "Bạn cần quyền CUSTOMER_PROFILE_VIEW với phạm vi GLOBAL để xem khách hàng.");
    }
    if (route.kind === "detail") {
      if ([...request.nextUrl.searchParams.keys()].length) {
        return fail(400, "INVALID_QUERY", "Chi tiết khách hàng không nhận tham số truy vấn.");
      }
      const { payload } = await gatewayAdminFetch(request, `/admin/customers/${route.customerId}`);
      const item = projectCustomer(payload);
      return item ? jsonNoStore({ item }) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ hồ sơ chưa hợp lệ.");
    }
    const query = parseCustomerQuery(request.nextUrl.searchParams);
    if (!query) return fail(400, "INVALID_QUERY", "Tham số tìm kiếm khách hàng không hợp lệ.");
    const params = new URLSearchParams({ limit: String(query.limit), offset: String(query.offset) });
    if (query.q) params.set("q", query.q);
    if (query.status) params.set("status", query.status);
    const { payload } = await gatewayAdminFetch(request, `/admin/customers?${params.toString()}`);
    const result = projectList(payload, query.limit, query.offset);
    return result ? jsonNoStore(result) : fail(502, "INVALID_UPSTREAM_RESPONSE", "Phản hồi từ dịch vụ hồ sơ chưa hợp lệ.");
  } catch (cause) {
    if (cause instanceof EmployeeAuthorizationError) return fail(cause.status, cause.code, cause.message);
    return gatewayAdminFailure(cause, "Dịch vụ hồ sơ đang gián đoạn; vui lòng thử lại sau.");
  }
}
