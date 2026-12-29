package com.hvduong.identity.application.iam.impl;

import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.hvduong.identity.application.audit.AuditService;
import com.hvduong.identity.application.iam.PermissionSyncService;
import com.hvduong.identity.domain.entity.IamRoleAssignmentRow;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRoleAssignmentMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRolePermissionMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.session.BffSessionStore;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

@Slf4j
@Service
@RequiredArgsConstructor
public class PermissionSyncServiceImpl implements PermissionSyncService {

    static final String ACTION_SYNC_FAILED = "IAM_PERMISSION_SYNC_FAILED";

    private final IamRoleAssignmentMapper roleAssignmentMapper;
    private final IamRolePermissionMapper rolePermissionMapper;
    private final IdentityPrincipalMapper principalMapper;
    private final KeycloakAdminClient keycloakAdminClient;
    private final AuditService auditService;
    private final BffSessionStore bffSessionStore;

    @Override
    @Transactional(readOnly = true)
    public List<String> resolveEffectivePermissions(UUID principalId) {
        if (principalId == null) {
            return List.of();
        }
        List<String> permissions = rolePermissionMapper.findEffectivePermissionCodesByPrincipal(
                principalId, OffsetDateTime.now());
        if (permissions == null || permissions.isEmpty()) {
            return List.of();
        }
        return new ArrayList<>(new LinkedHashSet<>(permissions));
    }

    @Override
    @Transactional(readOnly = true)
    public List<PermissionSyncService.PermissionGrant> resolveEffectivePermissionGrants(UUID principalId) {
        if (principalId == null) {
            return List.of();
        }
        List<IamRolePermissionMapper.PermissionGrantRow> rows =
                rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(
                        principalId, OffsetDateTime.now());
        if (rows == null || rows.isEmpty()) {
            return List.of();
        }
        // SUPER_ADMIN catalogue grants can overlap explicit role grants;
        // collapse identical (permission, scope) pairs before syncing.
        return rows.stream()
                .map(r -> new PermissionSyncService.PermissionGrant(
                        r.getPermissionCode(), r.getScopeType(), r.getScopeId()))
                .distinct()
                .toList();
    }

    @Override
    public SyncResult syncPrincipal(UUID principalId, boolean forceRelogin, Trigger trigger, UUID actorId) {
        if (principalId == null) {
            return SyncResult.failed(null, "PRINCIPAL_ID_REQUIRED");
        }

        IdentityPrincipalRow principal;
        try {
            principal = principalMapper.findById(principalId);
        } catch (Exception ex) {
            log.error("Failed to load principal while syncing permissions [principalId={}, trigger={}]",
                    principalId, trigger, ex);
            auditFailure(principalId, trigger, actorId, "PRINCIPAL_LOOKUP_FAILED", ex.getMessage());
            return SyncResult.failed(principalId, "PRINCIPAL_LOOKUP_FAILED");
        }

        if (principal == null) {
            auditFailure(principalId, trigger, actorId, "PRINCIPAL_NOT_FOUND", "Principal does not exist");
            return SyncResult.failed(principalId, "PRINCIPAL_NOT_FOUND");
        }
        if (principal.getIdpSubject() == null || principal.getIdpSubject().isBlank()) {
            auditFailure(principalId, trigger, actorId, "PRINCIPAL_NOT_LINKED",
                    "Principal is not linked to a Keycloak subject");
            return SyncResult.failed(principalId, "PRINCIPAL_NOT_LINKED");
        }

        List<PermissionSyncService.PermissionGrant> grants;
        try {
            grants = resolveEffectivePermissionGrants(principalId);
            List<String> grantStrings = grants.stream()
                    .map(PermissionSyncServiceImpl::grantString)
                    .toList();
            keycloakAdminClient.updateUserPermissionsWithGrants(
                    principal.getIdpSubject(), grantStrings, principal.getPrincipalType());
        } catch (Exception ex) {
            log.error("Keycloak permission sync failed [principalId={}, idpSubject={}, trigger={}]",
                    principalId, principal.getIdpSubject(), trigger, ex);
            auditFailure(principalId, trigger, actorId, "KEYCLOAK_SYNC_FAILED", ex.getMessage());
            return SyncResult.failed(principalId, "KEYCLOAK_SYNC_FAILED");
        }

        if (forceRelogin) {
            revokeSessions(principalId, principal.getIdpSubject(), trigger, actorId);
        }

        int permissionCount = (int) grants.stream()
                .map(PermissionSyncService.PermissionGrant::permission)
                .distinct()
                .count();
        log.info("Synced {} permission(s) / {} grant(s) to Keycloak [principalId={}, trigger={}, forceRelogin={}]",
                permissionCount, grants.size(), principalId, trigger, forceRelogin);
        return SyncResult.ok(principalId, permissionCount, grants.size());
    }

    @Override
    public int syncAllPrincipalsForRole(UUID roleId, boolean forceRelogin, Trigger trigger, UUID actorId) {
        if (roleId == null) {
            return 0;
        }
        List<IamRoleAssignmentRow> active = roleAssignmentMapper.findActiveByRoleId(roleId, OffsetDateTime.now());
        if (active == null || active.isEmpty()) {
            return 0;
        }

        Set<UUID> principalIds = new LinkedHashSet<>();
        for (IamRoleAssignmentRow assignment : active) {
            if (assignment.getPrincipalId() != null) {
                principalIds.add(assignment.getPrincipalId());
            }
        }

        int synced = 0;
        for (UUID principalId : principalIds) {
            if (syncPrincipal(principalId, forceRelogin, trigger, actorId).success()) {
                synced++;
            }
        }
        return synced;
    }

    @Override
    public int syncAllActiveEmployees() {
        List<UUID> principalIds;
        try {
            principalIds = principalMapper.findActiveEmployeePrincipalIds();
        } catch (Exception ex) {
            log.error("Startup permission resync could not list active employees", ex);
            return 0;
        }
        if (principalIds == null || principalIds.isEmpty()) {
            return 0;
        }
        int synced = 0;
        for (UUID principalId : principalIds) {
            try {
                if (syncPrincipal(principalId, false, Trigger.STARTUP_RESYNC, null).success()) {
                    synced++;
                }
            } catch (Exception ex) {
                // One broken principal must not stop the rest of the resync.
                log.error("Startup permission resync failed [principalId={}]", principalId, ex);
            }
        }
        log.info("Startup permission resync synced {}/{} active employee(s)", synced, principalIds.size());
        return synced;
    }

    @Override
    public boolean syncPrincipalIfTokenGrantsStale(
            UUID principalId, Collection<String> tokenGrants, List<PermissionGrant> effectiveGrants) {
        if (principalId == null || tokenGrants == null || effectiveGrants == null) {
            return false;
        }
        Set<String> token = new HashSet<>();
        for (String grant : tokenGrants) {
            String normalized = normalizeGrantString(grant);
            if (normalized != null) {
                token.add(normalized);
            }
        }
        Set<String> effective = new HashSet<>();
        for (PermissionGrant grant : effectiveGrants) {
            if (grant != null && grant.permission() != null && !grant.permission().isBlank()) {
                effective.add(grantString(grant));
            }
        }
        if (token.equals(effective)) {
            return false;
        }
        // Grants present in the token but no longer effective are a
        // reduction: revoke sessions so the stale token stops working.
        // Purely additive drift only needs the attribute refreshed; the
        // next token refresh then carries the new grants.
        boolean reduction = !effective.containsAll(token);
        log.info("Token permission grants drifted from IAM grants [principalId={}, tokenGrants={}, effectiveGrants={}, reduction={}]",
                principalId, token.size(), effective.size(), reduction);
        return syncPrincipal(principalId, reduction, Trigger.TOKEN_GRANT_DRIFT, principalId).success();
    }

    /** Wire format shared with the Keycloak attribute: GLOBAL is unscoped. */
    static String grantString(PermissionGrant grant) {
        String scopeType = grant.scopeType() != null && !grant.scopeType().isBlank()
                ? grant.scopeType() : "GLOBAL";
        return grant.permission() + "#" + scopeType
                + (!"GLOBAL".equals(scopeType) && grant.scopeId() != null && !grant.scopeId().isBlank()
                        ? "#" + grant.scopeId() : "");
    }

    /** Normalize a token grant string; a stray scope id on GLOBAL is dropped. */
    static String normalizeGrantString(String grant) {
        if (grant == null) {
            return null;
        }
        String trimmed = grant.trim();
        if (trimmed.isEmpty()) {
            return null;
        }
        String[] parts = trimmed.split("#", -1);
        if (parts.length >= 2 && "GLOBAL".equals(parts[1])) {
            return parts[0] + "#GLOBAL";
        }
        return trimmed;
    }

    private void revokeSessions(UUID principalId, String idpSubject, Trigger trigger, UUID actorId) {
        if (bffSessionStore != null) {
            try {
                bffSessionStore.removeSessionsByPrincipalId(principalId);
            } catch (Exception ex) {
                log.error("Failed to remove BFF sessions [principalId={}, trigger={}]", principalId, trigger, ex);
                auditFailure(principalId, trigger, actorId, "BFF_SESSION_REVOKE_FAILED", ex.getMessage());
            }
        } else {
            log.warn("BffSessionStore unavailable; skipped BFF session revocation [principalId={}]", principalId);
        }

        try {
            keycloakAdminClient.logoutUserStrict(idpSubject);
        } catch (Exception ex) {
            log.error("Failed to revoke Keycloak sessions [principalId={}, idpSubject={}, trigger={}]",
                    principalId, idpSubject, trigger, ex);
            auditFailure(principalId, trigger, actorId, "KEYCLOAK_LOGOUT_FAILED", ex.getMessage());
        }
    }

    private void auditFailure(UUID principalId, Trigger trigger, UUID actorId, String reasonCode, String message) {
        auditService.recordAudit(
                actorId != null ? "EMPLOYEE" : "SYSTEM",
                actorId,
                null,
                ACTION_SYNC_FAILED,
                "PRINCIPAL",
                principalId != null ? principalId.toString() : null,
                "FAILURE",
                reasonCode,
                null,
                null,
                Map.of(
                        "trigger", trigger != null ? trigger.name() : "UNKNOWN",
                        "message", message != null ? message : ""
                )
        );
    }
}
