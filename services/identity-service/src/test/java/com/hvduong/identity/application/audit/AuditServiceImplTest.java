package com.hvduong.identity.application.audit;

import com.hvduong.identity.application.audit.impl.AuditServiceImpl;
import com.hvduong.identity.domain.entity.IdentityAuditLogRow;
import com.hvduong.identity.infrastructure.outbox.AuditEventOutboxWriter;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityAuditLogMapper;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;

class AuditServiceImplTest {

    @Test
    void swallowsLocalAuditFailuresSoLoginIsNeverBlocked() {
        IdentityAuditLogMapper mapper = mock(IdentityAuditLogMapper.class);
        AuditEventOutboxWriter writer = mock(AuditEventOutboxWriter.class);
        doThrow(new IllegalStateException("audit table unavailable")).when(mapper).insert(any());
        AuditService service = new AuditServiceImpl(mapper, writer, new ObjectMapper());

        assertThatCode(() -> service.recordAudit("CUSTOMER", UUID.randomUUID(), null, "LOGIN_SUCCESS",
                "AUTH", "subject", "SUCCESS", null, null, null, Map.of()))
                .doesNotThrowAnyException();
    }

    @Test
    void normalizesFailedOutcomeToFailureForTheAuditCheckConstraint() {
        // identity_audit_log allows only SUCCESS/DENIED/FAILURE; the startup
        // permission resync audited failures as FAILED, aborting the
        // /users/me transaction and breaking login.
        IdentityAuditLogMapper mapper = mock(IdentityAuditLogMapper.class);
        AuditEventOutboxWriter writer = mock(AuditEventOutboxWriter.class);
        AuditService service = new AuditServiceImpl(mapper, writer, new ObjectMapper());

        service.recordAudit("SYSTEM", null, null, "IAM_PERMISSION_SYNC_FAILED",
                "PRINCIPAL", UUID.randomUUID().toString(), "FAILED", "KEYCLOAK_SYNC_FAILED",
                null, null, Map.of("trigger", "STARTUP_RESYNC"));

        ArgumentCaptor<IdentityAuditLogRow> row = ArgumentCaptor.forClass(IdentityAuditLogRow.class);
        verify(mapper).insert(row.capture());
        assertThat(row.getValue().getOutcome()).isEqualTo("FAILURE");
    }

    @Test
    void swallowsOutboxFailuresSoLoginIsNeverBlocked() {
        IdentityAuditLogMapper mapper = mock(IdentityAuditLogMapper.class);
        AuditEventOutboxWriter writer = mock(AuditEventOutboxWriter.class);
        doThrow(new IllegalStateException("outbox unavailable")).when(writer)
                .append(any(), any(), anyString(), any(), anyString(), any(), any(), any(), any(), any(), any(), any());
        AuditService service = new AuditServiceImpl(mapper, writer, new ObjectMapper());

        assertThatCode(() -> service.recordAudit("CUSTOMER", UUID.randomUUID(), null, "LOGIN_SUCCESS",
                "AUTH", "subject", "SUCCESS", null, null, null, Map.of()))
                .doesNotThrowAnyException();
    }
}
