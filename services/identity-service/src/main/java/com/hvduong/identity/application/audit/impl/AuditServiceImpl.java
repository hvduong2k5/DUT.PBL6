package com.hvduong.identity.application.audit.impl;

import com.hvduong.identity.application.audit.AuditService;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.domain.entity.IdentityAuditLogRow;
import com.hvduong.identity.infrastructure.outbox.AuditEventOutboxWriter;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityAuditLogMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.OffsetDateTime;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;

@Slf4j
@Service
@RequiredArgsConstructor
public class AuditServiceImpl implements AuditService {

    private final IdentityAuditLogMapper auditLogMapper;
    private final AuditEventOutboxWriter auditEventOutboxWriter;
    private final ObjectMapper objectMapper;

    @Override
    @Transactional(propagation = Propagation.REQUIRED)
    public void recordAudit(
            String actorKind,
            UUID actorPrincipalId,
            String actorClientId,
            String actionCode,
            String targetType,
            String targetId,
            String outcome,
            String reasonCode,
            String correlationId,
            String sourceIp,
            Map<String, Object> details
    ) {
        // identity_audit_log only allows SUCCESS/DENIED/FAILURE (V4 check
        // constraint). Normalize aliases such as FAILED here so a caller
        // using the audit-event vocabulary cannot abort the surrounding
        // transaction (which broke /users/me and login when the startup
        // permission resync audited its failure with outcome=FAILED).
        String normalizedOutcome = normalizeOutcome(outcome);
        try {
            IdentityAuditLogRow row = new IdentityAuditLogRow();
            row.setAuditId(UUID.randomUUID());
            row.setOccurredAt(OffsetDateTime.now());
            row.setActorKind(actorKind != null ? actorKind : "SYSTEM");
            row.setActorPrincipalId(actorPrincipalId);
            row.setActorClientId(actorClientId);
            row.setActionCode(actionCode);
            row.setTargetType(targetType);
            row.setTargetId(targetId);
            row.setOutcome(normalizedOutcome);
            row.setReasonCode(reasonCode);
            row.setCorrelationId(correlationId);
            row.setSourceIp(sourceIp);

            if (details != null && !details.isEmpty()) {
                row.setDetails(objectMapper.writeValueAsString(details));
            } else {
                row.setDetails("{}");
            }

            auditLogMapper.insert(row);
            auditEventOutboxWriter.append(
                    row.getAuditId(),
                    row.getOccurredAt(),
                    row.getActorKind(),
                    actorPrincipalId,
                    actionCode,
                    targetType,
                    targetId,
                    normalizedOutcome,
                    reasonCode,
                    correlationId,
                    sourceIp,
                    details);
        } catch (Exception ex) {
            log.error("Failed to write identity audit log for action: {}", actionCode, ex);
        }
    }

    static String normalizeOutcome(String outcome) {
        if (outcome == null || outcome.isBlank()) {
            return "SUCCESS";
        }
        return switch (outcome.trim().toUpperCase(Locale.ROOT)) {
            case "SUCCESS", "DENIED", "FAILURE" -> outcome.trim().toUpperCase(Locale.ROOT);
            case "FAILED", "ERROR" -> "FAILURE";
            default -> "FAILURE";
        };
    }
}
