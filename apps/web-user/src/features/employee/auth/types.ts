import { parseIdentityPermissionGrants, type IdentityProfile, type IdentityPermissionGrant } from "@/lib/auth/identity";

import { canUseFulfillment } from "../packing/fulfillment-types";

export const ADMIN_PERMISSIONS = [
  "traceability.read_internal",
  "traceability.read_evidence",
  "traceability.create",
  "traceability.edit",
  "traceability.submit",
  "traceability.approve",
  "traceability.publish",
  "traceability.suspend",
  "traceability.archive",

  "PROCUREMENT_VIEW",
  "PROCUREMENT_MANAGE",
  "PROCUREMENT_APPROVE",
  "PROCUREMENT_RECEIVE",
  "PROCUREMENT_VARIANCE_RESOLVE",
  "ADMIN_DASHBOARD_VIEW",
  "B2B_REQUEST_VIEW",
  "B2B_REQUEST_ASSIGN",
  "B2B_REQUEST_INFO_REQUEST",
  "B2B_FILE_VIEW",
  "B2B_QUOTE_DRAFT",
  "B2B_QUOTE_ISSUE",
  "B2B_QUOTE_WITHDRAW",
  "B2B_QUOTE_REJECT",
  "B2B_ORDER_CONVERT",
  "PRODUCT_VIEW",
  "PRODUCT_MANAGE",
  "CATALOG_VIEW",
  "CATALOG_MANAGE",
  "CATALOG_APPROVE",
  "INVENTORY_VIEW",
  "INVENTORY_MANAGEMENT_VIEW",
  "BATCH_VIEW",
  "ANALYTICS_SUPPLY_VIEW",
  "WAREHOUSE_WORKBENCH_VIEW",
  "INVENTORY_RECEIPT_CREATE",
  "INVENTORY_ISSUE_CREATE",
  "INVENTORY_ADJUSTMENT_CREATE",
  "ORDER_VIEW",
  "ORDER_SENSITIVE_VIEW",
  "PACKING_TASK_VIEW",
  "PACKING_MANAGEMENT_VIEW",
  "FULFILLMENT_TASK_READ",
  "PACKING_WORKBENCH_VIEW",
  "PACKING_CHECKLIST_UPDATE",
  "PACKING_TASK_COMPLETE",
  "SHIPMENT_VIEW",
  "SHIPMENT_EXECUTE",
  "SHIPMENT_ASSIGN",
  "SHIPMENT_MANAGEMENT_VIEW",
  "DELIVERY_WORKBENCH_VIEW",
  "SHIPMENT_SENSITIVE_VIEW",
  "PAYMENT_VIEW",
  "PAYMENT_RECONCILIATION_VIEW",
  "PAYMENT_SENSITIVE_VIEW",
  "PAYMENT_REFUND_VIEW",
  "PAYMENT_CASE_RESOLVE",
  "PAYMENT_CASE_DECIDE",
  "PAYMENT_REFUND_APPROVE",
  "PAYMENT_REFUND_EXECUTE",
  "PAYMENT_REFUND_VERIFY",
  "RETURN_CASE_VIEW",
  "RETURN_REPLACEMENT_ISSUE",
  "RETURN_GOODS_VIEW",
  "RETURN_GOODS_RECEIVE",
  "RETURN_GOODS_INSPECTION_VIEW",
  "RETURN_GOODS_INSPECT",
  "RETURN_CASE_REVIEW",
  "RETURN_CASE_DECIDE",
  "RETURN_CASE_REFUND_WITHOUT_RETURN",
  "RETURN_EVIDENCE_VIEW",
  "RETURN_FINANCIAL_VIEW",
  "TICKET_QUEUE_VIEW",
  "TICKET_CLAIM",
  "TICKET_NOTE_WRITE",
  "TICKET_REPLY",
  "TICKET_TRANSITION",
  "TICKET_CONVERSATION_VIEW",
  "TICKET_CONTEXT_VIEW",
  "TICKET_INTERNAL_NOTE_VIEW",
  "EMPLOYEE_ACCOUNT_VIEW",
  "EMPLOYEE_ACCOUNT_CREATE",
  "EMPLOYEE_ACCOUNT_UPDATE",
  "EMPLOYEE_ACCOUNT_LOCK",
  "ROLE_VIEW",
  "ROLE_MANAGE",
  "PERMISSION_VIEW",
  "PERMISSION_MANAGE",
  "ROLE_ASSIGN",
  "ACCESS_REVIEW_VIEW",
  "AUDIT_VIEW",
  "PROMOTION_VIEW",
  "PROMOTION_MANAGE",
  "CUSTOMER_PROFILE_VIEW",
  "USER_PASSWORD_RESET",
  "USER_SESSION_REVOKE",
  "EMPLOYEE_INVITE",
  "EMPLOYEE_INVITATION_REVOKE",
  // Remaining identity catalogue codes (iam_permissions): the registry must
  // cover the whole catalogue so a SUPER_ADMIN session is not under-counted
  // against the permission catalogue page.
  "ANALYTICS_DASHBOARD_VIEW",
  "AUDIT_LOG_EXPORT",
  "AUDIT_LOG_VIEW",
  "CONTENT_ARTICLE_APPROVE",
  "CONTENT_ARTICLE_CREATE",
  "CONTENT_ARTICLE_EDIT",
  "CONTENT_ARTICLE_HIDE",
  "CONTENT_ARTICLE_PUBLISH",
  "CONTENT_ARTICLE_REJECT",
  "CONTENT_ARTICLE_SUBMIT",
  "CONTENT_ARTICLE_VIEW",
  "EMPLOYEE_COMPLIANCE_VIEW",
  "EMPLOYEE_PROFILE_CREATE",
  "EMPLOYEE_PROFILE_SENSITIVE_VIEW",
  "EMPLOYEE_PROFILE_VIEW",
  "FULFILLMENT_MEDIA_READ_METADATA",
  "FULFILLMENT_MEDIA_UPLOAD",
  "FULFILLMENT_MEDIA_VIEW",
  "FULFILLMENT_TASK_ASSIGN_OTHER",
  "FULFILLMENT_TASK_ASSIGN_SELF",
  "FULFILLMENT_TASK_BLOCK",
  "FULFILLMENT_TASK_READ_HISTORY",
  "FULFILLMENT_TASK_RESOLVE_BLOCK",
  "FULFILLMENT_TASK_SEAL",
  "FULFILLMENT_TASK_WORK",
  "MARKETING_BUDGET_EDIT",
  "MARKETING_CAMPAIGN_VIEW",
  "MARKETING_CHANNEL_MANAGE",
  "MARKETING_EXECUTION_MANAGE",
  "MARKETING_FINANCE_VIEW",
  "MARKETING_KPI_VIEW",
  "MARKETING_PLAN_APPROVE",
  "MARKETING_PLAN_EDIT",
  "MARKETING_PLAN_SUBMIT",
  "ORDER_CANCEL_REQUEST",
  "ORDER_HOLD_MANAGE",
  "ORDER_RECOVERY_EXECUTE",
  "RETURN_GOODS_DISPOSITION_APPROVE",
  "RETURN_GOODS_DISPOSITION_PROPOSE",
  "RETURN_GOODS_DISPOSITION_VIEW",
  "USER_STATUS_MANAGE",
  "USER_VIEW"
] as const;

export type AdminPermission = (typeof ADMIN_PERMISSIONS)[number];
export type EmployeePermission = AdminPermission;
// Role codes are data-driven by Access Management. UI authorization must use atomic permissions, not this value.
export type AdminRole = string;

export interface AdminSession {
  permissionGrants?: IdentityPermissionGrant[];
  authenticated: true;
  employee: { employeeId: string; displayName: string; email: string; jobTitle: string; department: string };
  roles: AdminRole[];
  // Identity catalogue is the source of truth: codes seeded after this
  // registry was written must still count (live catalogue 152 vs registry 139).
  permissions: string[];
  scopes: Array<{ resource: string; level: "ALL" | "ASSIGNED_ONLY" }>;
  version: number;
}
export type EmployeeSession = AdminSession;

/**
 * IAM grants whose names differ from the web admin vocabulary. The identity
 * service authorises the administration surfaces with USER_VIEW, while the
 * employee pages and the Access Review action were drafted against
 * EMPLOYEE_ACCOUNT_VIEW / ACCESS_REVIEW_VIEW; likewise the catalog IAM
 * grants (CATALOG_VIEW / CATALOG_MANAGE) satisfy the catalog workspace's
 * PRODUCT_* gates. Expansion happens here, at the single session projection
 * point, so every consumer sees the same session.
 */
const IAM_GRANT_ALIASES: Record<string, string[]> = {
  SHIPMENT_ASSIGN: ["SHIPMENT_ASSIGN", "SHIPMENT_MANAGEMENT_VIEW"],
  SHIPMENT_EXECUTE: ["SHIPMENT_EXECUTE", "DELIVERY_WORKBENCH_VIEW"],
  USER_VIEW: ["USER_VIEW", "EMPLOYEE_ACCOUNT_VIEW", "ACCESS_REVIEW_VIEW"],
  CATALOG_VIEW: ["CATALOG_VIEW", "PRODUCT_VIEW"],
  CATALOG_MANAGE: ["CATALOG_MANAGE", "PRODUCT_MANAGE"],
};

export function toEmployeeSession(profile: IdentityProfile): EmployeeSession | undefined {
  if (profile.principalType !== "EMPLOYEE") return undefined;
  const traceGrants = (profile.permissionGrants ?? []).filter((grant) => grant.permissionCode.startsWith("traceability.") && (grant.scopeType === "GLOBAL" && !grant.scopeId || grant.scopeType === "WAREHOUSE" && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u.test(grant.scopeId ?? "")));
  const grantedTracePermissions = new Set(traceGrants.map((grant) => grant.permissionCode));
  // AUDIT_VIEW is scope-required: only valid GLOBAL/WAREHOUSE grants count, and
  // a WAREHOUSE grant must never be projected as a global audit scope.
  const auditGrants = (profile.permissionGrants ?? []).filter((grant) => grant.permissionCode === "AUDIT_VIEW" && (grant.scopeType === "GLOBAL" && !grant.scopeId || grant.scopeType === "WAREHOUSE" && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u.test(grant.scopeId ?? "")));
  const permissions = profile.permissions
    .filter((permission) => !permission.startsWith("traceability.") || grantedTracePermissions.has(permission))
    .filter((permission) => permission !== "AUDIT_VIEW" || auditGrants.length > 0)
    .filter((permission) => permission !== "FULFILLMENT_TASK_READ" || canUseFulfillment(profile))
    .flatMap((item) => IAM_GRANT_ALIASES[item] ?? [item])
    .filter((item) => /^[A-Za-z][A-Za-z0-9_.]*$/u.test(item))
    // Alias expansion can duplicate a code that is also granted directly
    // (e.g. USER_VIEW -> EMPLOYEE_ACCOUNT_VIEW); count each permission once.
    .filter((item, index, all) => all.indexOf(item) === index);
  const global = profile.roles.some((role) => role.scopeType === "GLOBAL" || !role.scopeType);
  const resources = new Set<string>();
  for (const permission of permissions) {
    if (permission.startsWith("INVENTORY_") || permission === "BATCH_VIEW" || permission === "WAREHOUSE_WORKBENCH_VIEW") resources.add("INVENTORY");
    if (permission.startsWith("PACKING_")) resources.add("PACKING_TASK");
    if (permission.startsWith("SHIPMENT_") || permission === "DELIVERY_WORKBENCH_VIEW") resources.add("SHIPMENT");
  }
  const primaryRole = profile.roles[0];
  return {
    authenticated: true,
    employee: {
      employeeId: profile.principalId,
      displayName: profile.displayName,
      email: profile.email,
      jobTitle: primaryRole?.roleName ?? primaryRole?.roleCode ?? "Nhân viên",
      department: primaryRole?.scopeId ?? primaryRole?.scopeType ?? "O Mạ"
    },
    roles: profile.roles.map((role) => role.roleCode),
    ...(profile.permissionGrants ? { permissionGrants: profile.permissionGrants } : {}),
    permissions: [...new Set(permissions)],
    scopes: [
      ...[...resources].map((resource) => ({ resource, level: global ? "ALL" as const : "ASSIGNED_ONLY" as const })),
      ...(auditGrants.length ? [{ resource: "AUDIT", level: auditGrants.some((grant) => grant.scopeType === "GLOBAL" && !grant.scopeId) ? "ALL" as const : "ASSIGNED_ONLY" as const }] : []),
      ...(traceGrants.some((grant) => grant.permissionCode === "traceability.read_internal") ? [{ resource: "TRACEABILITY", level: traceGrants.some((grant) => grant.permissionCode === "traceability.read_internal" && grant.scopeType === "GLOBAL") ? "ALL" as const : "ASSIGNED_ONLY" as const }] : [])
    ],
    version: 1
  };
}

export function parseAdminSession(value: unknown): AdminSession | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const source = value as Record<string, unknown>;
  const employee = source.employee && typeof source.employee === "object" && !Array.isArray(source.employee) ? source.employee as Record<string, unknown> : undefined;
  if (source.authenticated !== true || !employee || !Array.isArray(source.roles) || !Array.isArray(source.permissions) || !Array.isArray(source.scopes) || !Number.isInteger(source.version)) return undefined;
  const roles = source.roles.filter((item): item is AdminRole => typeof item === "string" && Boolean(item.trim()));
  const permissions = source.permissions.filter((item): item is string => typeof item === "string" && /^[A-Za-z][A-Za-z0-9_.]*$/u.test(item));
  if (roles.length !== source.roles.length || permissions.length !== source.permissions.length) return undefined;
  const scopes: AdminSession["scopes"] = source.scopes.flatMap((item): AdminSession["scopes"] => {
    if (!item || typeof item !== "object" || Array.isArray(item)) return [];
    const scope = item as Record<string, unknown>;
    return typeof scope.resource === "string" && (scope.level === "ALL" || scope.level === "ASSIGNED_ONLY") ? [{ resource: scope.resource, level: scope.level }] : [];
  });
  if (scopes.length !== source.scopes.length || [employee.employeeId, employee.displayName, employee.email, employee.jobTitle, employee.department].some((item) => typeof item !== "string")) return undefined;
  const permissionGrants = source.permissionGrants === undefined ? undefined : parseIdentityPermissionGrants(source.permissionGrants);
  if (source.permissionGrants !== undefined && !permissionGrants) return undefined;
  return { authenticated: true, employee: employee as AdminSession["employee"], roles, permissions: [...new Set(permissions)], scopes, ...(permissionGrants ? {permissionGrants} : {}), version: source.version as number };
}
