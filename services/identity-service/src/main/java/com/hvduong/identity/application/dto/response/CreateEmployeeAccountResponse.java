package com.hvduong.identity.application.dto.response;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.UUID;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CreateEmployeeAccountResponse {
    private UUID principalId;
    private String email;
    private String principalType;
    private String provisioningStatus;
    private boolean created;
    private boolean reusedExistingAccount;
    private String temporaryPassword;
    private UUID assignmentId;
    private String roleCode;
    private String scopeType;
}
