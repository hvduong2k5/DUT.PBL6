import type { EmployeeSession } from "@/features/employee/auth/types";

/**
 * Promotion and Profile verify the signed staff JWT themselves and require a
 * GLOBAL grant. A scoped grant must never open these workspaces; a legacy
 * session without grant detail falls back to the permission list, and the
 * backend still makes the final decision.
 */
export function hasGlobalPermission(
  session: Pick<EmployeeSession, "permissions" | "permissionGrants">,
  permission: string
): boolean {
  if (!(session.permissions as readonly string[]).includes(permission)) return false;
  if (!session.permissionGrants) return true;
  return session.permissionGrants.some(
    (grant) => grant.permissionCode === permission && grant.scopeType === "GLOBAL" && !grant.scopeId
  );
}

/**
 * Supply analytics gate, shared by the page and its BFF route. The backend
 * scoped mode requires ANALYTICS_SUPPLY_VIEW#GLOBAL; the legacy inventory
 * pair (INVENTORY_MANAGEMENT_VIEW + BATCH_VIEW) keeps opening the workspace
 * for warehouse staff who predate the analytics grant.
 */
export function canViewSupplyAnalytics(
  session: Pick<EmployeeSession, "permissions" | "permissionGrants">
): boolean {
  if (hasGlobalPermission(session, "ANALYTICS_SUPPLY_VIEW")) return true;
  const permissions = session.permissions as readonly string[];
  return permissions.includes("INVENTORY_MANAGEMENT_VIEW") && permissions.includes("BATCH_VIEW");
}
