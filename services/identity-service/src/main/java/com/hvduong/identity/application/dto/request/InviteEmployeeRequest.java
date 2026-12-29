package com.hvduong.identity.application.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class InviteEmployeeRequest {
    @Builder.Default
    private int validDays = 7;
    private String idpSubject;
    private String email;
}

