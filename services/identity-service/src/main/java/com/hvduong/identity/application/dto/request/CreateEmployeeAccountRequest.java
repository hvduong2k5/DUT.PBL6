package com.hvduong.identity.application.dto.request;

import jakarta.validation.constraints.Email;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CreateEmployeeAccountRequest {
    @NotBlank
    @Email
    @Size(max = 254)
    private String email;
    @Size(max = 120)
    private String firstName;
    @Size(max = 120)
    private String lastName;
    @Size(min = 8, max = 128)
    private String temporaryPassword;
    @Size(max = 64)
    private String roleCode;
    @Size(max = 32)
    private String scopeType;
    @Size(max = 128)
    private String scopeId;
}
