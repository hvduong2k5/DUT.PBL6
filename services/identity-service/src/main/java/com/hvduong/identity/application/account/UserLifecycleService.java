package com.hvduong.identity.application.account;

import com.hvduong.identity.common.response.PageResponse;
import com.hvduong.identity.application.dto.response.AdminUserDetailResponse;
import com.hvduong.identity.application.dto.response.AdminUserItemResponse;
import com.hvduong.identity.application.dto.request.CreateEmployeeAccountRequest;
import com.hvduong.identity.application.dto.response.CreateEmployeeAccountResponse;
import com.hvduong.identity.application.dto.response.UserProfileResponse;

import java.util.Collection;
import java.util.Optional;
import java.util.UUID;

public interface UserLifecycleService {
    default Optional<UserProfileResponse> getProfileBySubject(String idpIssuer, String idpSubject, String email) {
        return getProfileBySubject(idpIssuer, idpSubject, email, null);
    }

    /**
     * @param tokenPermissionGrants the {@code permission_grants} claim of the
     *        caller's token, or null when the token carries none. For an
     *        ACTIVE employee the claim is reconciled against the effective
     *        IAM grants so catalogue seeds added after the account was
     *        created reach the Keycloak attribute (and the next token)
     *        instead of leaving downstream claim checks at 403.
     */
    Optional<UserProfileResponse> getProfileBySubject(
            String idpIssuer, String idpSubject, String email, Collection<String> tokenPermissionGrants);

    void suspendAccount(UUID principalId, String reason, UUID actorPrincipalId);

    void reactivateAccount(UUID principalId, UUID actorPrincipalId);

    default PageResponse<AdminUserItemResponse> listUsers(String type, String status, int page, int size, UUID actorId) {
        return listUsers(type, status, null, null, null, null, null, page, size, actorId);
    }

    PageResponse<AdminUserItemResponse> listUsers(
            String type,
            String status,
            UUID roleId,
            String roleCode,
            String scopeType,
            String scopeId,
            String search,
            int page,
            int size,
            UUID actorId
    );

    AdminUserDetailResponse getUserDetail(UUID principalId, UUID actorId);

    CreateEmployeeAccountResponse createEmployeeAccount(CreateEmployeeAccountRequest request, UUID actorId);

    void adminResetPassword(UUID principalId, String newPassword, boolean temporary, UUID actorId);

    void revokeUserSessions(UUID principalId, UUID actorId);

    void changeOwnPassword(UUID actorId, String currentPassword, String newPassword);
}
