package com.hvduong.identity.application.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PasswordSessionRequest {
    @jakarta.validation.constraints.NotBlank
    @jakarta.validation.constraints.Email
    @jakarta.validation.constraints.Size(max = 254)
    private String email;

    @jakarta.validation.constraints.NotBlank
    @jakarta.validation.constraints.Size(max = 128)
    @lombok.ToString.Exclude
    private String password;

    /** "mobile" chọn native client; vắng mặt hoặc giá trị khác dùng public web client. */
    private String clientType;
}
