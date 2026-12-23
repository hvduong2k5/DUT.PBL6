package com.hvduong.identity.application.audit;

import com.hvduong.identity.application.audit.impl.AuditServiceImpl;
import com.hvduong.identity.infrastructure.outbox.AuditEventOutboxWriter;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityAuditLogMapper;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.junit.jupiter.api.Test;

import java.util.Map;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThatCode;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.mock;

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
