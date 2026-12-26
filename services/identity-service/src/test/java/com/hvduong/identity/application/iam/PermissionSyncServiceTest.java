package com.hvduong.identity.application.iam;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;
import static org.mockito.Mockito.times;

import java.util.List;
import java.util.UUID;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.test.util.ReflectionTestUtils;

import com.hvduong.identity.application.audit.AuditService;
import com.hvduong.identity.common.enums.PrincipalType;
import com.hvduong.identity.application.iam.impl.PermissionSyncServiceImpl;
import com.hvduong.identity.domain.entity.IamRoleAssignmentRow;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRoleAssignmentMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRolePermissionMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.session.BffSessionStore;

@ExtendWith(MockitoExtension.class)
class PermissionSyncServiceTest {

    @Mock
    private IamRoleAssignmentMapper roleAssignmentMapper;
    @Mock
    private IamRolePermissionMapper rolePermissionMapper;
    @Mock
    private IdentityPrincipalMapper principalMapper;
    @Mock
    private KeycloakAdminClient keycloakAdminClient;
    @Mock
    private AuditService auditService;
    @Mock
    private BffSessionStore bffSessionStore;

    private PermissionSyncServiceImpl service;

    @BeforeEach
    void setUp() {
        service = new PermissionSyncServiceImpl(
                roleAssignmentMapper, rolePermissionMapper, principalMapper, keycloakAdminClient, auditService, bffSessionStore);
    }

    @Test
    void resolveEffectivePermissions_ReadsFromIamDatabase() {
        UUID principalId = UUID.randomUUID();
        when(rolePermissionMapper.findEffectivePermissionCodesByPrincipal(eq(principalId), any()))
                .thenReturn(List.of("order:read", "order:update"));

        List<String> permissions = service.resolveEffectivePermissions(principalId);

        assertThat(permissions).containsExactly("order:read", "order:update");
    }

    @Test
    void syncPrincipal_PushesRecomputedPermissionsWithoutRelogin() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject("kc-sub-1");
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());

        when(principalMapper.findById(principalId)).thenReturn(principal);
        IamRolePermissionMapper.PermissionGrantRow grantRow = new IamRolePermissionMapper.PermissionGrantRow();
        grantRow.setPermissionCode("order:read");
        grantRow.setScopeType("GLOBAL");
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of(grantRow));

        PermissionSyncService.SyncResult result = service.syncPrincipal(
                principalId, false, PermissionSyncService.Trigger.ROLE_ASSIGN, null);

        assertThat(result.success()).isTrue();
        assertThat(result.permissionCount()).isEqualTo(1);
        assertThat(result.grantCount()).isEqualTo(1);
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-sub-1"), eq(List.of("order:read#GLOBAL")), eq(PrincipalType.EMPLOYEE.name()));
        verify(bffSessionStore, never()).removeSessionsByPrincipalId(any());
        verify(keycloakAdminClient, never()).logoutUserStrict(any());
    }

    @Test
    void syncProcurementGrantsPreservesWarehouseScopeWithoutForcingRelogin() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject("kc-procurement");
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());
        when(principalMapper.findById(principalId)).thenReturn(principal);
        var grants = List.of("PROCUREMENT_VIEW", "PROCUREMENT_MANAGE", "PROCUREMENT_APPROVE",
                "PROCUREMENT_RECEIVE", "PROCUREMENT_VARIANCE_RESOLVE").stream().map(code -> {
                    var grant = new IamRolePermissionMapper.PermissionGrantRow();
                    grant.setPermissionCode(code);
                    boolean warehouse = code.equals("PROCUREMENT_RECEIVE") || code.equals("PROCUREMENT_VARIANCE_RESOLVE");
                    grant.setScopeType(warehouse ? "WAREHOUSE" : "GLOBAL");
                    grant.setScopeId(warehouse ? "WH-HCM-01" : null);
                    return grant;
                }).toList();
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(grants);

        var result = service.syncPrincipal(principalId, false, PermissionSyncService.Trigger.MANUAL_RESYNC, null);

        assertThat(result.success()).isTrue();
        assertThat(result.grantCount()).isEqualTo(5);
        verify(keycloakAdminClient).updateUserPermissionsWithGrants("kc-procurement", List.of(
                "PROCUREMENT_VIEW#GLOBAL", "PROCUREMENT_MANAGE#GLOBAL", "PROCUREMENT_APPROVE#GLOBAL",
                "PROCUREMENT_RECEIVE#WAREHOUSE#WH-HCM-01", "PROCUREMENT_VARIANCE_RESOLVE#WAREHOUSE#WH-HCM-01"), "EMPLOYEE");
        verify(bffSessionStore, never()).removeSessionsByPrincipalId(any());
        verify(keycloakAdminClient, never()).logoutUserStrict(any());
    }

    @Test
    void syncPrincipal_ForceReloginDropsBffAndKeycloakSessions() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject("kc-sub-2");
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());

        when(principalMapper.findById(principalId)).thenReturn(principal);
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of());

        service.syncPrincipal(principalId, true, PermissionSyncService.Trigger.ROLE_REVOKE, null);

        verify(bffSessionStore).removeSessionsByPrincipalId(principalId);
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-sub-2"), eq(List.of()), eq(PrincipalType.EMPLOYEE.name()));
        verify(keycloakAdminClient).logoutUserStrict("kc-sub-2");
    }

    @Test
    void syncPrincipal_PreservesPromotionPermissionScopesWithoutRelogin() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject("kc-promotion-employee");
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());
        when(principalMapper.findById(principalId)).thenReturn(principal);

        IamRolePermissionMapper.PermissionGrantRow view = new IamRolePermissionMapper.PermissionGrantRow();
        view.setPermissionCode("PROMOTION_VIEW");
        view.setScopeType("GLOBAL");
        IamRolePermissionMapper.PermissionGrantRow manage = new IamRolePermissionMapper.PermissionGrantRow();
        manage.setPermissionCode("PROMOTION_MANAGE");
        manage.setScopeType("GLOBAL");
        IamRolePermissionMapper.PermissionGrantRow scoped = new IamRolePermissionMapper.PermissionGrantRow();
        scoped.setPermissionCode("PROMOTION_VIEW");
        scoped.setScopeType("WAREHOUSE");
        scoped.setScopeId("WH-HCM-01");
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of(view, manage, scoped));

        PermissionSyncService.SyncResult result = service.syncPrincipal(
                principalId, false, PermissionSyncService.Trigger.ROLE_PERMISSION_CHANGE, null);

        assertThat(result.success()).isTrue();
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-promotion-employee"),
                eq(List.of("PROMOTION_VIEW#GLOBAL", "PROMOTION_MANAGE#GLOBAL", "PROMOTION_VIEW#WAREHOUSE#WH-HCM-01")),
                eq(PrincipalType.EMPLOYEE.name()));
        verify(bffSessionStore, never()).removeSessionsByPrincipalId(any());
        verify(keycloakAdminClient, never()).logoutUserStrict(any());
    }

    @Test
    void syncPrincipal_KeycloakFailureIsAuditedAndNotThrown() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject("kc-sub-3");
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());

        when(principalMapper.findById(principalId)).thenReturn(principal);
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of());
        org.mockito.Mockito.doThrow(new RuntimeException("keycloak down"))
                .when(keycloakAdminClient).updateUserPermissionsWithGrants(any(), any(), any());

        PermissionSyncService.SyncResult result = service.syncPrincipal(
                principalId, false, PermissionSyncService.Trigger.ROLE_PERMISSION_CHANGE, UUID.randomUUID());

        assertThat(result.success()).isFalse();
        assertThat(result.errorCode()).isEqualTo("KEYCLOAK_SYNC_FAILED");
        verify(auditService).recordAudit(
                any(), any(), any(), eq("IAM_PERMISSION_SYNC_FAILED"), eq("PRINCIPAL"),
                eq(principalId.toString()), eq("FAILURE"), eq("KEYCLOAK_SYNC_FAILED"), any(), any(), any());
    }

    @Test
    void syncPrincipal_UnlinkedPrincipalReportsFailure() {
        UUID principalId = UUID.randomUUID();
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject(null);

        when(principalMapper.findById(principalId)).thenReturn(principal);

        PermissionSyncService.SyncResult result = service.syncPrincipal(
                principalId, false, PermissionSyncService.Trigger.MANUAL_RESYNC, null);

        assertThat(result.success()).isFalse();
        assertThat(result.errorCode()).isEqualTo("PRINCIPAL_NOT_LINKED");
        verify(keycloakAdminClient, never()).updateUserPermissionsWithGrants(any(), any(), any());
    }

    @Test
    void syncAllPrincipalsForRole_SyncsEachDistinctHolderOnce() {
        UUID roleId = UUID.randomUUID();
        UUID p1 = UUID.randomUUID();
        UUID p2 = UUID.randomUUID();

        IamRoleAssignmentRow a1 = new IamRoleAssignmentRow();
        a1.setPrincipalId(p1);
        a1.setRoleId(roleId);
        IamRoleAssignmentRow a2 = new IamRoleAssignmentRow();
        a2.setPrincipalId(p1);
        a2.setRoleId(roleId);
        IamRoleAssignmentRow a3 = new IamRoleAssignmentRow();
        a3.setPrincipalId(p2);
        a3.setRoleId(roleId);

        when(roleAssignmentMapper.findActiveByRoleId(eq(roleId), any())).thenReturn(List.of(a1, a2, a3));

        IdentityPrincipalRow principal1 = new IdentityPrincipalRow();
        principal1.setPrincipalId(p1);
        principal1.setIdpSubject("kc-1");
        principal1.setPrincipalType(PrincipalType.EMPLOYEE.name());
        IdentityPrincipalRow principal2 = new IdentityPrincipalRow();
        principal2.setPrincipalId(p2);
        principal2.setIdpSubject("kc-2");
        principal2.setPrincipalType(PrincipalType.EMPLOYEE.name());
        when(principalMapper.findById(p1)).thenReturn(principal1);
        when(principalMapper.findById(p2)).thenReturn(principal2);
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(any(), any())).thenReturn(List.of());

        int synced = service.syncAllPrincipalsForRole(
                roleId, true, PermissionSyncService.Trigger.ROLE_DISABLE, null);

        assertThat(synced).isEqualTo(2);
        verify(bffSessionStore).removeSessionsByPrincipalId(p1);
        verify(bffSessionStore).removeSessionsByPrincipalId(p2);
        verify(keycloakAdminClient, times(2)).updateUserPermissionsWithGrants(any(), any(), any());
    }

    @Test
    void superAdminCatalogueGrantsResolveGloballyWithoutDuplicates() {
        UUID principalId = UUID.randomUUID();
        // Mapper UNION returns the full current catalogue for an ACTIVE GLOBAL
        // SUPER_ADMIN assignment, including permissions seeded after V48.
        when(rolePermissionMapper.findEffectivePermissionCodesByPrincipal(eq(principalId), any()))
                .thenReturn(List.of("AUDIT_VIEW", "ROLE_VIEW", "ROLE_VIEW", "FUTURE_PERMISSION"));
        assertThat(service.resolveEffectivePermissions(principalId))
                .containsExactly("AUDIT_VIEW", "ROLE_VIEW", "FUTURE_PERMISSION");

        var rows = List.of("ROLE_VIEW", "AUDIT_VIEW", "FUTURE_PERMISSION", "ROLE_VIEW").stream().map(code -> {
            var row = new IamRolePermissionMapper.PermissionGrantRow();
            row.setPermissionCode(code);
            row.setScopeType("GLOBAL");
            return row;
        }).toList();
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(rows);
        assertThat(service.resolveEffectivePermissionGrants(principalId))
                .extracting(g -> g.permission() + "#" + g.scopeType())
                .containsExactly("ROLE_VIEW#GLOBAL", "AUDIT_VIEW#GLOBAL", "FUTURE_PERMISSION#GLOBAL");
    }

    private IdentityPrincipalRow employee(UUID principalId, String subject) {
        IdentityPrincipalRow principal = new IdentityPrincipalRow();
        principal.setPrincipalId(principalId);
        principal.setIdpSubject(subject);
        principal.setPrincipalType(PrincipalType.EMPLOYEE.name());
        principal.setProvisioningStatus("ACTIVE");
        return principal;
    }

    private IamRolePermissionMapper.PermissionGrantRow grantRow(String code, String scopeType, String scopeId) {
        var row = new IamRolePermissionMapper.PermissionGrantRow();
        row.setPermissionCode(code);
        row.setScopeType(scopeType);
        row.setScopeId(scopeId);
        return row;
    }

    @Test
    void syncAllActiveEmployees_SyncsEveryActiveEmployeeAndContinuesPastFailures() {
        UUID ok = UUID.randomUUID();
        UUID unlinked = UUID.randomUUID();
        when(principalMapper.findActiveEmployeePrincipalIds()).thenReturn(List.of(ok, unlinked));
        when(principalMapper.findById(ok)).thenReturn(employee(ok, "kc-ok"));
        IdentityPrincipalRow broken = employee(unlinked, null);
        when(principalMapper.findById(unlinked)).thenReturn(broken);
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(ok), any()))
                .thenReturn(List.of(grantRow("CUSTOMER_PROFILE_VIEW", "GLOBAL", null)));

        int synced = service.syncAllActiveEmployees();

        assertThat(synced).isEqualTo(1);
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-ok"), eq(List.of("CUSTOMER_PROFILE_VIEW#GLOBAL")), eq("EMPLOYEE"));
    }

    @Test
    void staleTokenMissingSeededGrant_SyncsAdditivelyWithoutRelogin() {
        // Account created before V50 seeded CUSTOMER_PROFILE_VIEW: the token
        // snapshot lacks it while effective grants already include it.
        UUID principalId = UUID.randomUUID();
        when(principalMapper.findById(principalId)).thenReturn(employee(principalId, "kc-super"));
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of(
                        grantRow("ROLE_VIEW", "GLOBAL", null),
                        grantRow("CUSTOMER_PROFILE_VIEW", "GLOBAL", null)));

        boolean synced = service.syncPrincipalIfTokenGrantsStale(
                principalId,
                List.of("ROLE_VIEW#GLOBAL"),
                List.of(new PermissionSyncService.PermissionGrant("ROLE_VIEW", "GLOBAL", null),
                        new PermissionSyncService.PermissionGrant("CUSTOMER_PROFILE_VIEW", "GLOBAL", null)));

        assertThat(synced).isTrue();
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-super"),
                eq(List.of("ROLE_VIEW#GLOBAL", "CUSTOMER_PROFILE_VIEW#GLOBAL")),
                eq("EMPLOYEE"));
        verify(bffSessionStore, never()).removeSessionsByPrincipalId(any());
        verify(keycloakAdminClient, never()).logoutUserStrict(any());
    }

    @Test
    void staleTokenCarryingRevokedGrant_SyncsAndForcesRelogin() {
        UUID principalId = UUID.randomUUID();
        when(principalMapper.findById(principalId)).thenReturn(employee(principalId, "kc-revoked"));
        when(rolePermissionMapper.findEffectivePermissionGrantsByPrincipal(eq(principalId), any()))
                .thenReturn(List.of(grantRow("ROLE_VIEW", "GLOBAL", null)));

        boolean synced = service.syncPrincipalIfTokenGrantsStale(
                principalId,
                List.of("ROLE_VIEW#GLOBAL", "CUSTOMER_PROFILE_VIEW#GLOBAL"),
                List.of(new PermissionSyncService.PermissionGrant("ROLE_VIEW", "GLOBAL", null)));

        assertThat(synced).isTrue();
        verify(keycloakAdminClient).updateUserPermissionsWithGrants(
                eq("kc-revoked"), eq(List.of("ROLE_VIEW#GLOBAL")), eq("EMPLOYEE"));
        verify(bffSessionStore).removeSessionsByPrincipalId(principalId);
        verify(keycloakAdminClient).logoutUserStrict("kc-revoked");
    }

    @Test
    void currentTokenGrants_DoNotSyncEvenWithStrayGlobalScopeId() {
        UUID principalId = UUID.randomUUID();

        boolean synced = service.syncPrincipalIfTokenGrantsStale(
                principalId,
                List.of("CUSTOMER_PROFILE_VIEW#GLOBAL#stray-scope-id", "ORDER_VIEW#WAREHOUSE#WH-1"),
                List.of(new PermissionSyncService.PermissionGrant("CUSTOMER_PROFILE_VIEW", "GLOBAL", null),
                        new PermissionSyncService.PermissionGrant("ORDER_VIEW", "WAREHOUSE", "WH-1")));

        assertThat(synced).isFalse();
        verify(keycloakAdminClient, never()).updateUserPermissionsWithGrants(any(), any(), any());
    }
}
