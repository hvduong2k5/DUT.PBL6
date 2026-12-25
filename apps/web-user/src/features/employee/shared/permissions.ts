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
