package com.hvduong.identity.application.account.impl;

import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;

import org.keycloak.representations.idm.UserRepresentation;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.LinkedMultiValueMap;
import org.springframework.util.MultiValueMap;
import org.springframework.web.client.RestTemplate;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.application.account.UserLifecycleService;
import com.hvduong.identity.application.audit.AuditService;
import com.hvduong.identity.application.dto.response.AdminUserDetailResponse;
import com.hvduong.identity.application.dto.response.AdminUserItemResponse;
import com.hvduong.identity.application.dto.response.PermissionGrantResponse;
import com.hvduong.identity.application.dto.response.UserProfileResponse;
import com.hvduong.identity.application.dto.response.UserRoleScopeResponse;
import com.hvduong.identity.application.dto.request.AssignRoleRequest;
import com.hvduong.identity.application.dto.request.CreateEmployeeAccountRequest;
import com.hvduong.identity.application.dto.response.CreateEmployeeAccountResponse;
import com.hvduong.identity.application.iam.PermissionSyncService;
import com.hvduong.identity.application.iam.RoleAssignmentService;
import com.hvduong.identity.common.enums.PrincipalType;
import com.hvduong.identity.common.enums.ProvisioningStatus;
import com.hvduong.identity.common.response.PageResponse;
import com.hvduong.identity.domain.entity.IamRoleAssignmentRow;
import com.hvduong.identity.domain.entity.IamRolePermissionRow;
import com.hvduong.identity.domain.entity.IamRoleRow;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.domain.entity.OutboxEventRow;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRoleAssignmentMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRoleMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IamRolePermissionMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.OutboxEventMapper;
import com.hvduong.identity.infrastructure.session.BffSessionStore;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

@Slf4j
@Service
@RequiredArgsConstructor
public class UserLifecycleServiceImpl implements UserLifecycleService {

    private final IdentityPrincipalMapper principalMapper;
    private final IamRoleAssignmentMapper roleAssignmentMapper;
    private final IamRoleMapper roleMapper;
    private final IamRolePermissionMapper rolePermissionMapper;
    private final OutboxEventMapper outboxEventMapper;
    private final KeycloakAdminClient keycloakAdminClient;
    private final AuditService auditService;
    private final ObjectMapper objectMapper;
    private final RestTemplate restTemplate;

    private final BffSessionStore bffSessionStore;
    private final PermissionSyncService permissionSyncService;
    private final RoleAssignmentService roleAssignmentService;

    @Value("${spring.security.oauth2.resourceserver.jwt.issuer-uri}")
    private String issuer;

    @Value("${keycloak.server-url}")
    private String serverUrl;

    @Value("${keycloak.realm}")
    private String realm;

    @Value("${keycloak.public-client-id:frontend-web}")
    private String publicClientId;

    @Value("${app.kafka.topics.identity-events:identity.events.v1}")
    private String identityEventsTopic;

    @Override
    // Not read-only: token grant drift reconciliation may write an audit
    // row when the Keycloak sync fails.
    @Transactional
    public Optional<UserProfileResponse> getProfileBySubject(
            String idpIssuer, String idpSubject, String email, Collection<String> tokenPermissionGrants) {
        IdentityPrincipalRow principal = principalMapper.findByIssuerAndSubject(idpIssuer, idpSubject);
        if (principal == null) {
            return Optional.empty();
        }

        // The owner realm uses openid without an email claim. Resolve display
        // data through the already-bound IdP subject rather than treating a
        // username or caller header as an email address.
        if (email == null || email.isBlank()) {
            try {
                email = keycloakAdminClient.getUserById(principal.getIdpSubject())
                        .map(UserRepresentation::getEmail).orElse(null);
            } catch (Exception ex) {
                // Display email is optional; a Keycloak lookup failure must not
                // turn /users/me into IDENTITY_UNAVAILABLE for staff sessions.
                log.warn("Could not resolve profile email from Keycloak [principalId={}]", principal.getPrincipalId(), ex);
            }
        }

        List<IamRoleAssignmentRow> assignments = roleAssignmentMapper.findActiveByPrincipal(
                principal.getPrincipalId(),
                OffsetDateTime.now());

        Set<String> effectivePermissions = new LinkedHashSet<>();
        List<UserRoleScopeResponse> roleDtos = new ArrayList<>();
        Set<PermissionGrantResponse> grants = new LinkedHashSet<>();

        if (assignments != null) {
            for (IamRoleAssignmentRow a : assignments) {
                String roleCode = a.getRoleId() != null ? a.getRoleId().toString() : "UNKNOWN";
                String roleName = null;
                if (roleMapper != null && a.getRoleId() != null) {
                    IamRoleRow role = roleMapper.findById(a.getRoleId());
                    if (role == null || !Boolean.TRUE.equals(role.getIsEnabled())) {
                        continue;
                    }
                    if (role != null) {
                        roleCode = role.getRoleCode();
                        roleName = role.getRoleName();
                    }
                }
                if (rolePermissionMapper != null && a.getRoleId() != null) {
                    List<IamRolePermissionRow> permRows = rolePermissionMapper.findByRoleId(a.getRoleId());
                    if (permRows != null) {
                        for (IamRolePermissionRow p : permRows) {
                            if (p.getPermissionCode() != null && !p.getPermissionCode().isBlank()) {
                                effectivePermissions.add(p.getPermissionCode());
                                grants.add(new PermissionGrantResponse(p.getPermissionCode(), a.getScopeType(), a.getScopeId()));
                            }
                        }
                    }
                }
                roleDtos.add(UserRoleScopeResponse.builder()
                        .assignmentId(a.getAssignmentId())
                        .roleId(a.getRoleId())
                        .roleCode(roleCode)
                        .roleName(roleName)
                        .scopeType(a.getScopeType())
                        .scopeId(a.getScopeId())
                        .assignmentStatus(a.getAssignmentStatus())
                        .validFrom(a.getValidFrom())
                        .validUntil(a.getValidUntil())
                        .assignedByPrincipalId(a.getAssignedByPrincipalId())
                        .reason(a.getReason())
                        .createdAt(a.getCreatedAt())
                        .build());
            }
        }

        // Effective grants are the IAM source of truth (SUPER_ADMIN resolves
        // the whole catalogue); static role rows under-report new permissions
        // such as CUSTOMER_PROFILE_VIEW. GLOBAL is unscoped: drop stray scopeId.
        java.util.List<PermissionSyncService.PermissionGrant> effectiveGrants = null;
        try {
            var effective = permissionSyncService.resolveEffectivePermissionGrants(principal.getPrincipalId());
            effectiveGrants = effective;
            if (effective != null && !effective.isEmpty()) {
                grants.clear();
                effectivePermissions.clear();
                for (var grant : effective) {
                    String scopeType = grant.scopeType() != null ? grant.scopeType() : "GLOBAL";
                    grants.add(new PermissionGrantResponse(grant.permission(), scopeType,
                            "GLOBAL".equals(scopeType) ? null : grant.scopeId()));
                    effectivePermissions.add(grant.permission());
                }
            }
        } catch (Exception ex) {
            log.warn("Could not resolve effective grants [principalId={}]", principal.getPrincipalId(), ex);
        }

        // Self-heal the Keycloak projection when this token was minted from a
        // stale permission_grants attribute (account created before a
        // catalogue seed such as CUSTOMER_PROFILE_VIEW). The profile already
        // reports effective grants; without this, services verifying the
        // signed claim keep answering 403 after every re-login.
        if (tokenPermissionGrants != null && effectiveGrants != null
                && "EMPLOYEE".equals(principal.getPrincipalType())
                && "ACTIVE".equals(principal.getProvisioningStatus())) {
            try {
                permissionSyncService.syncPrincipalIfTokenGrantsStale(
                        principal.getPrincipalId(), tokenPermissionGrants, effectiveGrants);
            } catch (Exception ex) {
                log.warn("Could not reconcile token permission grants [principalId={}]",
                        principal.getPrincipalId(), ex);
            }
        }

        return Optional.of(UserProfileResponse.builder()
                .principalId(principal.getPrincipalId())
                .idpSubject(principal.getIdpSubject())
                .email(email)
                .principalType(principal.getPrincipalType())
                .provisioningStatus(principal.getProvisioningStatus())
                .roles(roleDtos)
                .permissions(new ArrayList<>(effectivePermissions))
                .permissionGrants(new ArrayList<>(grants))
                .build());
    }

    @Override
    @Transactional
    public void suspendAccount(UUID principalId, String reason, UUID actorPrincipalId) {
        // RULE 1: ADMIN không được phép tự khóa tài khoản của chính mình
        if (actorPrincipalId != null && actorPrincipalId.equals(principalId)) {
            throw new IllegalArgumentException("ADMIN không được phép tự khóa tài khoản của chính mình.");
        }

        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Principal not found: " + principalId);
        }

        if (principal.getIdpSubject() != null && actorPrincipalId != null
                && principal.getIdpSubject().equals(actorPrincipalId.toString())) {
            throw new IllegalArgumentException("ADMIN không được phép tự khóa tài khoản của chính mình.");
        }

        // RULE 2: Chặn khóa tài khoản có vai trò ADMIN
        if (isAdmin(principalId)) {
            throw new IllegalStateException("Không thể khóa tài khoản có vai trò ADMIN.");
        }

        int updated = principalMapper.updateProvisioningStatus(
                principalId,
                ProvisioningStatus.SUSPENDED.name(),
                principal.getIdpSubject(),
                principal.getVersion());

        if (updated == 0) {
            throw new IllegalStateException("Optimistic lock conflict when suspending principal: " + principalId);
        }

        if (principal.getIdpSubject() != null) {
            try {
                keycloakAdminClient.setUserEnabled(principal.getIdpSubject(), false);
                keycloakAdminClient.logoutUser(principal.getIdpSubject());
            } catch (Exception ex) {
                log.warn("Failed to disable user {} in Keycloak: {}", principal.getIdpSubject(), ex.getMessage());
            }
        }
        if (bffSessionStore != null) {
            bffSessionStore.removeSessionsByPrincipalId(principalId);
        }

        auditService.recordAudit(
                actorPrincipalId == null ? "SYSTEM" : "EMPLOYEE",
                actorPrincipalId,
                null,
                "SUSPEND_ACCOUNT",
                "PRINCIPAL",
                principalId.toString(),
                "SUCCESS",
                reason,
                null,
                null,
                lifecycleAuditDetails(principal, ProvisioningStatus.SUSPENDED.name(), reason));

        enqueueOutboxEvent(principalId, identityEventsTopic + ".UserSuspended", Map.of(
                "principalId", principalId.toString(),
                "reason", reason != null ? reason : "Administrative suspension",
                "suspendedAt", OffsetDateTime.now().toString()));
    }

    @Override
    @Transactional
    public void reactivateAccount(UUID principalId, UUID actorPrincipalId) {
        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Principal not found: " + principalId);
        }

        int updated = principalMapper.updateProvisioningStatus(
                principalId,
                ProvisioningStatus.ACTIVE.name(),
                principal.getIdpSubject(),
                principal.getVersion());

        if (updated == 0) {
            throw new IllegalStateException("Optimistic lock conflict when reactivating principal: " + principalId);
        }

        if (principal.getIdpSubject() != null) {
            try {
                keycloakAdminClient.setUserEnabled(principal.getIdpSubject(), true);
            } catch (Exception ex) {
                log.warn("Failed to enable user {} in Keycloak: {}", principal.getIdpSubject(), ex.getMessage());
            }
        }

        // Grants may have changed while the account was suspended. Re-project the
        // current IAM state before the user can obtain a new token.
        if (permissionSyncService != null) {
            permissionSyncService.syncPrincipal(
                    principalId, false, PermissionSyncService.Trigger.ACCOUNT_STATUS_CHANGE, actorPrincipalId);
        }

        auditService.recordAudit(
                actorPrincipalId == null ? "SYSTEM" : "EMPLOYEE",
                actorPrincipalId,
                null,
                "REACTIVATE_ACCOUNT",
                "PRINCIPAL",
                principalId.toString(),
                "SUCCESS",
                null,
                null,
                null,
                lifecycleAuditDetails(principal, ProvisioningStatus.ACTIVE.name(), null));

        enqueueOutboxEvent(principalId, identityEventsTopic + ".UserReactivated", Map.of(
                "principalId", principalId.toString(),
                "reactivatedAt", OffsetDateTime.now().toString()));
    }

    @Override
    @Transactional(readOnly = true)
    public PageResponse<AdminUserItemResponse> listUsers(
            String type,
            String status,
            UUID roleId,
            String roleCode,
            String scopeType,
            String scopeId,
            String search,
            int page,
            int size,
            UUID actorId) {

        int validPage = Math.max(0, page);
        int validSize = size <= 0 ? 20 : Math.min(size, 100);
        int offset = validPage * validSize;
        OffsetDateTime now = OffsetDateTime.now();

        List<String> idpSubjects = Collections.emptyList();
        if (search != null && !search.isBlank()) {
            List<UserRepresentation> matchedUsers = keycloakAdminClient.searchUsers(search.trim(), 50);
            if (matchedUsers != null && !matchedUsers.isEmpty()) {
                idpSubjects = matchedUsers.stream().map(UserRepresentation::getId).filter(Objects::nonNull).toList();
            }
        }

        List<IdentityPrincipalRow> rows = principalMapper.findPage(
                type, status, roleId, roleCode, scopeType, scopeId, now,
                search != null && !search.isBlank() ? search.trim() : null, idpSubjects, offset, validSize);
        long totalItems = principalMapper.countTotal(
                type, status, roleId, roleCode, scopeType, scopeId, now,
                search != null && !search.isBlank() ? search.trim() : null, idpSubjects);
        int totalPages = (int) Math.ceil((double) totalItems / validSize);

        List<AdminUserItemResponse> items = new ArrayList<>();

        for (IdentityPrincipalRow row : rows) {
            String email = null;
            String firstName = null;
            String lastName = null;

            if (row.getIdpSubject() != null) {
                Optional<UserRepresentation> kcUserOpt = keycloakAdminClient.getUserById(row.getIdpSubject());
                if (kcUserOpt.isPresent()) {
                    UserRepresentation kcUser = kcUserOpt.get();
                    email = kcUser.getEmail();
                    firstName = kcUser.getFirstName();
                    lastName = kcUser.getLastName();
                }
            }

            List<String> roleCodes = new ArrayList<>();
            List<IamRoleAssignmentRow> assignments = roleAssignmentMapper.findActiveByPrincipal(row.getPrincipalId(),
                    now);
            if (assignments != null) {
                for (IamRoleAssignmentRow a : assignments) {
                    if (a.getRoleId() != null) {
                        IamRoleRow role = roleMapper.findById(a.getRoleId());
                        if (role != null) {
                            roleCodes.add(role.getRoleCode());
                        }
                    }
                }
            }

            items.add(AdminUserItemResponse.builder()
                    .principalId(row.getPrincipalId())
                    .idpSubject(row.getIdpSubject())
                    .email(email)
                    .firstName(firstName)
                    .lastName(lastName)
                    .principalType(row.getPrincipalType())
                    .provisioningStatus(row.getProvisioningStatus())
                    .createdAt(row.getCreatedAt())
                    .roles(roleCodes)
                    .build());
        }

        return PageResponse.<AdminUserItemResponse>builder()
                .items(items)
                .page(validPage)
                .size(validSize)
                .totalItems(totalItems)
                .totalPages(totalPages)
                .build();
    }

    @Override
    @Transactional(readOnly = true)
    public AdminUserDetailResponse getUserDetail(UUID principalId, UUID actorId) {

        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Không tìm thấy người dùng với ID: " + principalId);
        }

        String email = null;
        String firstName = null;
        String lastName = null;

        if (principal.getIdpSubject() != null) {
            Optional<UserRepresentation> kcUserOpt = keycloakAdminClient.getUserById(principal.getIdpSubject());
            if (kcUserOpt.isPresent()) {
                UserRepresentation kcUser = kcUserOpt.get();
                email = kcUser.getEmail();
                firstName = kcUser.getFirstName();
                lastName = kcUser.getLastName();
            }
        }

        List<IamRoleAssignmentRow> assignments = roleAssignmentMapper.findActiveByPrincipal(
                principal.getPrincipalId(),
                OffsetDateTime.now());

        Set<String> effectivePermissions = new LinkedHashSet<>();
        List<UserRoleScopeResponse> roleDtos = new ArrayList<>();

        if (assignments != null) {
            for (IamRoleAssignmentRow a : assignments) {
                String roleCode = a.getRoleId() != null ? a.getRoleId().toString() : "UNKNOWN";
                String roleName = null;
                if (roleMapper != null && a.getRoleId() != null) {
                    IamRoleRow role = roleMapper.findById(a.getRoleId());
                    if (role != null) {
                        roleCode = role.getRoleCode();
                        roleName = role.getRoleName();
                    }
                }
                if (rolePermissionMapper != null && a.getRoleId() != null) {
                    List<IamRolePermissionRow> permRows = rolePermissionMapper.findByRoleId(a.getRoleId());
                    if (permRows != null) {
                        for (IamRolePermissionRow p : permRows) {
                            if (p.getPermissionCode() != null && !p.getPermissionCode().isBlank()) {
                                effectivePermissions.add(p.getPermissionCode());
                            }
                        }
                    }
                }
                roleDtos.add(UserRoleScopeResponse.builder()
                        .assignmentId(a.getAssignmentId())
                        .roleId(a.getRoleId())
                        .roleCode(roleCode)
                        .roleName(roleName)
                        .scopeType(a.getScopeType())
                        .scopeId(a.getScopeId())
                        .assignmentStatus(a.getAssignmentStatus())
                        .validFrom(a.getValidFrom())
                        .validUntil(a.getValidUntil())
                        .assignedByPrincipalId(a.getAssignedByPrincipalId())
                        .reason(a.getReason())
                        .createdAt(a.getCreatedAt())
                        .build());
            }
        }

        return AdminUserDetailResponse.builder()
                .principalId(principal.getPrincipalId())
                .idpSubject(principal.getIdpSubject())
                .email(email)
                .firstName(firstName)
                .lastName(lastName)
                .principalType(principal.getPrincipalType())
                .provisioningStatus(principal.getProvisioningStatus())
                .createdAt(principal.getCreatedAt())
                .updatedAt(principal.getUpdatedAt())
                .roles(roleDtos)
                .permissions(new ArrayList<>(effectivePermissions))
                .build();
    }

    /**
     * Reuses an existing Keycloak account inside the direct employee
     * provisioning flow: the same login becomes the EMPLOYEE principal
     * instead of creating a duplicate Keycloak user. There is no standalone
     * customer-to-employee promotion endpoint or UI.
     */
    private void reuseExistingAccountAsEmployee(UUID principalId, UUID actorId) {
        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Không tìm thấy người dùng với ID: " + principalId);
        }
        if (PrincipalType.EMPLOYEE.matches(principal.getPrincipalType())
                && ProvisioningStatus.ACTIVE.matches(principal.getProvisioningStatus())) {
            return;
        }
        if (!PrincipalType.CUSTOMER.matches(principal.getPrincipalType())) {
            throw new IllegalStateException("Chỉ tài khoản CUSTOMER mới chuyển thành nhân viên được.");
        }
        if (principal.getIdpSubject() == null || principal.getIdpSubject().isBlank()) {
            throw new IllegalStateException("Tài khoản chưa được liên kết với Identity Provider.");
        }
        int updated = principalMapper.reuseAsEmployee(principalId, principal.getVersion());
        if (updated != 1) {
            throw new IllegalStateException("Tài khoản vừa thay đổi, vui lòng tải lại rồi thử lại.");
        }
        var sync = permissionSyncService.syncPrincipal(
                principalId, false, PermissionSyncService.Trigger.ACCOUNT_STATUS_CHANGE, actorId);
        if (!sync.success()) {
            throw new IllegalStateException("Đồng bộ quyền sang Identity Provider thất bại.");
        }
        auditService.recordAudit(
                actorId == null ? "SYSTEM" : "EMPLOYEE",
                actorId,
                null,
                "EMPLOYEE_ACCOUNT_REUSE_EXISTING_LOGIN",
                "PRINCIPAL",
                principalId.toString(),
                "SUCCESS",
                null,
                null,
                null,
                Map.of("fromPrincipalType", PrincipalType.CUSTOMER.name(),
                        "toPrincipalType", PrincipalType.EMPLOYEE.name()));
    }

    @Override
    @Transactional
    public CreateEmployeeAccountResponse createEmployeeAccount(CreateEmployeeAccountRequest request, UUID actorId) {
        String email = request.getEmail().trim().toLowerCase();
        boolean created = false;
        boolean reusedExistingAccount = false;
        String temporaryPassword = null;
        IdentityPrincipalRow principal = null;

        var existingUser = keycloakAdminClient.findUserByEmail(email);
        if (existingUser.isPresent()) {
            principal = principalMapper.findBySubject(existingUser.get().getId());
            if (principal == null) {
                principal = new IdentityPrincipalRow();
                principal.setPrincipalId(UUID.randomUUID());
                principal.setIdpIssuer(issuer);
                principal.setIdpSubject(existingUser.get().getId());
                principal.setPrincipalType(PrincipalType.EMPLOYEE.name());
                principal.setProvisioningStatus(ProvisioningStatus.ACTIVE.name());
                principal.setVersion(0L);
                principalMapper.insert(principal);
                created = true;
            } else if (PrincipalType.CUSTOMER.matches(principal.getPrincipalType())) {
                reuseExistingAccountAsEmployee(principal.getPrincipalId(), actorId);
                reusedExistingAccount = true;
                principal = principalMapper.findById(principal.getPrincipalId());
            } else if (!ProvisioningStatus.ACTIVE.matches(principal.getProvisioningStatus())) {
                int updated = principalMapper.updateProvisioningStatus(
                        principal.getPrincipalId(), ProvisioningStatus.ACTIVE.name(), null, principal.getVersion());
                if (updated != 1) {
                    throw new IllegalStateException("Tài khoản vừa thay đổi, vui lòng tải lại rồi thử lại.");
                }
                principal = principalMapper.findById(principal.getPrincipalId());
            }
            if (request.getTemporaryPassword() != null && !request.getTemporaryPassword().isBlank()) {
                keycloakAdminClient.resetUserPassword(
                        principal.getIdpSubject(), request.getTemporaryPassword(), true);
                temporaryPassword = request.getTemporaryPassword();
            }
        } else {
            temporaryPassword = request.getTemporaryPassword() != null && !request.getTemporaryPassword().isBlank()
                    ? request.getTemporaryPassword()
                    : "Tmp-" + UUID.randomUUID() + "!9";
            principal = new IdentityPrincipalRow();
            principal.setPrincipalId(UUID.randomUUID());
            principal.setIdpIssuer(issuer);
            principal.setPrincipalType(PrincipalType.EMPLOYEE.name());
            principal.setProvisioningStatus(ProvisioningStatus.ACTIVE.name());
            principal.setVersion(0L);
            String subject = keycloakAdminClient.createUser(
                    principal.getPrincipalId(), email,
                    request.getFirstName() == null ? "" : request.getFirstName(),
                    request.getLastName() == null ? "" : request.getLastName(),
                    temporaryPassword, PrincipalType.EMPLOYEE.name());
            principal.setIdpSubject(subject);
            principalMapper.insert(principal);
            // Force a password change on first sign-in for the temporary credential.
            keycloakAdminClient.resetUserPassword(subject, temporaryPassword, true);
            created = true;
        }

        UUID assignmentId = null;
        String roleCode = request.getRoleCode() == null ? null : request.getRoleCode().trim().toUpperCase();
        String scopeType = request.getScopeType() == null || request.getScopeType().isBlank()
                ? "GLOBAL" : request.getScopeType().trim().toUpperCase();
        if (roleCode != null && !roleCode.isBlank()) {
            IamRoleRow role = roleMapper.findByCode(roleCode);
            if (role == null) {
                throw new IllegalArgumentException("Không tìm thấy role: " + roleCode);
            }
            assignmentId = roleAssignmentService.assignRole(AssignRoleRequest.builder()
                    .principalId(principal.getPrincipalId())
                    .roleId(role.getRoleId())
                    .scopeType(scopeType)
                    .scopeId(request.getScopeId())
                    .reason("Direct employee account provisioning")
                    .build(), actorId);
        } else {
            var sync = permissionSyncService.syncPrincipal(
                    principal.getPrincipalId(), false,
                    PermissionSyncService.Trigger.ACCOUNT_STATUS_CHANGE, actorId);
            if (!sync.success()) {
                throw new IllegalStateException("Đồng bộ quyền sang Identity Provider thất bại.");
            }
        }

        auditService.recordAudit(
                actorId == null ? "SYSTEM" : "EMPLOYEE",
                actorId,
                null,
                "EMPLOYEE_ACCOUNT_PROVISION",
                "PRINCIPAL",
                principal.getPrincipalId().toString(),
                "SUCCESS",
                null,
                null,
                null,
                Map.of("created", created, "reusedExistingAccount", reusedExistingAccount,
                        "roleCode", roleCode == null ? "" : roleCode));

        return CreateEmployeeAccountResponse.builder()
                .principalId(principal.getPrincipalId())
                .email(email)
                .principalType(PrincipalType.EMPLOYEE.name())
                .provisioningStatus(ProvisioningStatus.ACTIVE.name())
                .created(created)
                .reusedExistingAccount(reusedExistingAccount)
                .temporaryPassword(temporaryPassword)
                .assignmentId(assignmentId)
                .roleCode(roleCode)
                .scopeType(roleCode == null ? null : scopeType)
                .build();
    }


    private void assertNotSelf(IdentityPrincipalRow principal, UUID principalId, UUID actorId, String action) {
        if (actorId != null && (actorId.equals(principalId)
                || (principal.getIdpSubject() != null && principal.getIdpSubject().equals(actorId.toString())))) {
            throw new IllegalArgumentException(
                    "Quản trị viên không được " + action + " tài khoản của chính mình qua giao diện quản trị. "
                            + "Hãy dùng tính năng cá nhân (đổi mật khẩu ở header) hoặc nhờ quản trị viên khác.");
        }
    }

    @Override
    @Transactional
    public void adminResetPassword(UUID principalId, String newPassword, boolean temporary, UUID actorId) {

        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Không tìm thấy người dùng với ID: " + principalId);
        }
        assertNotSelf(principal, principalId, actorId, "đặt lại mật khẩu cho");

        if (principal.getIdpSubject() == null || principal.getIdpSubject().isBlank()) {
            throw new IllegalStateException("Tài khoản chưa được liên kết với Identity Provider.");
        }

        keycloakAdminClient.resetUserPassword(principal.getIdpSubject(), newPassword, temporary);

        auditService.recordAudit(
                actorId == null ? "SYSTEM" : "EMPLOYEE",
                actorId,
                null,
                "ADMIN_RESET_PASSWORD",
                "PRINCIPAL",
                principalId.toString(),
                "SUCCESS",
                null,
                null,
                null,
                Map.of("temporary", temporary));
    }

    @Override
    @Transactional
    public void revokeUserSessions(UUID principalId, UUID actorId) {

        IdentityPrincipalRow principal = principalMapper.findById(principalId);
        if (principal == null) {
            throw new IllegalArgumentException("Không tìm thấy người dùng với ID: " + principalId);
        }
        assertNotSelf(principal, principalId, actorId, "thu hồi phiên đăng nhập của");

        if (principal.getIdpSubject() != null) {
            keycloakAdminClient.logoutUser(principal.getIdpSubject());
        }
        if (bffSessionStore != null) {
            bffSessionStore.removeSessionsByPrincipalId(principalId);
        }

        auditService.recordAudit(
                actorId == null ? "SYSTEM" : "EMPLOYEE",
                actorId,
                null,
                "REVOKE_USER_SESSIONS",
                "PRINCIPAL",
                principalId.toString(),
                "SUCCESS",
                null,
                null,
                null,
                Collections.emptyMap());
    }

    @Override
    public void changeOwnPassword(UUID actorId, String currentPassword, String newPassword) {
        if (actorId == null) {
            throw new IllegalArgumentException("Không xác định được danh tính người dùng.");
        }

        IdentityPrincipalRow principal = principalMapper.findById(actorId);
        if (principal == null) {
            principal = principalMapper.findBySubject(actorId.toString());
        }
        if (principal == null || principal.getIdpSubject() == null) {
            throw new IllegalArgumentException("Tài khoản không tồn tại trên hệ thống.");
        }

        Optional<UserRepresentation> kcUserOpt = keycloakAdminClient.getUserById(principal.getIdpSubject());
        if (kcUserOpt.isEmpty() || kcUserOpt.get().getEmail() == null) {
            throw new IllegalStateException("Không tìm thấy thông tin xác thực trên Identity Provider.");
        }

        String email = kcUserOpt.get().getEmail();

        // Xác thực mật khẩu cũ bằng cách gọi token endpoint
        String tokenUrl = buildTokenEndpoint();
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_FORM_URLENCODED);

        MultiValueMap<String, String> body = new LinkedMultiValueMap<>();
        body.add("grant_type", "password");
        body.add("client_id", publicClientId);
        body.add("username", email);
        body.add("password", currentPassword);

        try {
            restTemplate.postForEntity(tokenUrl, new HttpEntity<>(body, headers), String.class);
        } catch (Exception ex) {
            throw new IllegalArgumentException("Mật khẩu hiện tại không chính xác.");
        }

        // Cập nhật mật khẩu mới
        keycloakAdminClient.resetUserPassword(principal.getIdpSubject(), newPassword, false);

        auditService.recordAudit(
                principal.getPrincipalType(),
                actorId,
                null,
                "CHANGE_OWN_PASSWORD",
                "PRINCIPAL",
                actorId.toString(),
                "SUCCESS",
                null,
                null,
                null,
                Collections.emptyMap());
    }

    private Map<String, Object> lifecycleAuditDetails(IdentityPrincipalRow principal, String nextStatus, String reason) {
        Map<String, Object> details = new LinkedHashMap<>();
        details.put("principalId", principal.getPrincipalId().toString());
        details.put("before", Collections.singletonMap("provisioningStatus", principal.getProvisioningStatus()));
        details.put("after", Map.of("provisioningStatus", nextStatus));
        details.put("reason", reason);
        return details;
    }

    private boolean isAdmin(UUID principalId) {
        if (principalId == null)
            return false;
        return principalMapper.hasRoleCode(principalId, "ADMIN");
    }

    private String buildTokenEndpoint() {
        String baseUrl = serverUrl.endsWith("/") ? serverUrl.substring(0, serverUrl.length() - 1) : serverUrl;
        return baseUrl + "/realms/" + realm + "/protocol/openid-connect/token";
    }

    private void enqueueOutboxEvent(UUID principalId, String eventType, Object payload) {
        try {
            OutboxEventRow outboxEvent = new OutboxEventRow();
            outboxEvent.setEventId(UUID.randomUUID());
            outboxEvent.setAggregateType("IdentityPrincipal");
            outboxEvent.setAggregateId(principalId.toString());
            outboxEvent.setEventType(eventType);
            outboxEvent.setSchemaVersion(1);
            outboxEvent.setPartitionKey(principalId.toString());
            outboxEvent.setPayload(objectMapper.writeValueAsString(payload));
            outboxEvent.setDeliveryStatus("PENDING");
            outboxEvent.setAttemptCount(0);
            outboxEvent.setNextAttemptAt(OffsetDateTime.now());
            outboxEvent.setOccurredAt(OffsetDateTime.now());
            outboxEventMapper.insert(outboxEvent);
        } catch (Exception ex) {
            log.error("Failed to enqueue outbox event {} for principal {}", eventType, principalId, ex);
        }
    }
}
