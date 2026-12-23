package com.hvduong.identity.application.audit;

import java.util.Map;
import java.util.UUID;

public interface AuditService {

    /**
     * Records one security audit entry plus its redacted AuditRecordEvent in the
     * transactional outbox. Joins an existing transaction when present (so the
     * event commits or rolls back with the business change) and opens its own
     * transaction otherwise. Failures are swallowed: auditing must never block
     * login or logout.
     */
    void recordAudit(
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
    );
}
