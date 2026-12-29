import type { EmployeeSession } from "@/features/employee/auth/types";

export type AuditAccess = "global" | "scoped" | "none";

/**
 * AUDIT_VIEW is scope-required. Only a GLOBAL grant (no scopeId) opens the
 * whole-ledger workspace; a WAREHOUSE-scoped grant stays limited to its
 * warehouse and must never be projected as global audit access. A legacy
 * session without permission grants is treated as unscoped.
 */
export function auditAccess(session: Pick<EmployeeSession, "permissions" | "permissionGrants">): AuditAccess {
  if (!session.permissions.includes("AUDIT_VIEW")) return "none";
  if (!session.permissionGrants) return "global";
  const grants = session.permissionGrants.filter((grant) => grant.permissionCode === "AUDIT_VIEW");
  if (grants.some((grant) => grant.scopeType === "GLOBAL" && !grant.scopeId)) return "global";
  return grants.length ? "scoped" : "none";
}

export function canViewGlobalAudit(session: Pick<EmployeeSession, "permissions" | "permissionGrants">): boolean {
  return auditAccess(session) === "global";
}
