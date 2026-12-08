/**
 * Authenticated principal extracted from a verified Keycloak access token.
 * `permissions` holds scoped grants from the `permission_grants` claim
 * (for example `CATALOG_MANAGE#GLOBAL`); `roles` merges `realm_access.roles`,
 * per-client `resource_access` roles and a plain `roles` claim when present.
 */
export interface AuthenticatedUser {
  /** Keycloak `sub` claim. Matches `MediaFile.uploaderId` for owner checks. */
  id: string;
  roles: string[];
  permissions: string[];
  /** Trusted internal callers (gRPC from catalog/order) bypass per-user checks. */
  internal?: boolean;
}

/** True when the user holds the exact grant or any scoped variant (`CODE#SCOPE`). */
export function hasPermission(user: AuthenticatedUser, code: string): boolean {
  return user.permissions.some(
    (grant) => grant === '*' || grant === code || grant.startsWith(`${code}#`),
  );
}

export function hasRole(user: AuthenticatedUser, role: string): boolean {
  return user.roles.some((r) => r.toUpperCase() === role.toUpperCase());
}

export function isAdmin(user: AuthenticatedUser): boolean {
  return hasRole(user, 'ADMIN');
}
