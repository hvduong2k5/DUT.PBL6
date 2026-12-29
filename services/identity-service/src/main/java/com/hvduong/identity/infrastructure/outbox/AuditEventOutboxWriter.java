package com.hvduong.identity.infrastructure.outbox;

import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.domain.entity.OutboxEventRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.OutboxEventMapper;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

/**
 * Writes the shared AuditRecordEvent ({@code vn.omama.audit.record.v1}) to the
 * identity transactional outbox so the Audit Plane receives security-sensitive
 * actions. The local identity_audit_log row stays the source of truth; this
 * writer only exports a redacted, identifier-only projection.
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class AuditEventOutboxWriter {

    public static final String EVENT_TYPE = "vn.omama.audit.record.v1";
    public static final String TOPIC = "audit.events.v1";
    public static final String AGGREGATE_TYPE = "AUDIT";
    private static final String SOURCE = "urn:omama:identity-service";
    private static final String ZERO_HASH = "0".repeat(64);
    private static final int MAX_DEPTH = 4;
    private static final DateTimeFormatter TIME_FORMAT =
            DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT);

    /** Keys that may carry direct or indirect personal data; never exported. */
    private static final Set<String> PII_KEYS = Set.of(
            "email", "mail", "phone", "phonenumber", "fullname", "name", "address",
            "subject", "idpsubject", "password", "token", "accesstoken", "refreshtoken",
            "secret", "signedurl", "url", "ipaddress", "ip", "dateofbirth", "nationalid");

    private final OutboxEventMapper outboxEventMapper;
    private final ObjectMapper objectMapper;

    /** Routes an outbox event to its Kafka topic by event type. */
    public static String topicFor(String eventType, String identityEventsTopic, String auditEventsTopic) {
        return EVENT_TYPE.equals(eventType) ? auditEventsTopic : identityEventsTopic;
    }

    /**
     * Appends one audit event to the outbox inside the caller's transaction.
     * Never throws: auditing must not block authentication or business flows.
     *
     * @return the outbox event id, or {@code null} when the event could not be written
     */
    public UUID append(
            UUID auditId,
            OffsetDateTime occurredAt,
            String actorKind,
            UUID actorPrincipalId,
            String actionCode,
            String targetType,
            String targetId,
            String outcome,
            String reasonCode,
            String correlationId,
            String sourceIp,
            Map<String, Object> details
    ) {
        try {
            String entityType = normalizeEntityType(targetType);
            String entityId = firstNonBlank(targetId,
                    actorPrincipalId != null ? actorPrincipalId.toString() : null,
                    actorKind,
                    "unknown");
            ChainPoint previous = latestChainPoint(entityId);
            long sequence = previous.sequence + 1;
            String actorId = actorPrincipalId != null ? actorPrincipalId.toString() : firstNonBlank(actorKind, "SYSTEM");
            String actorRole = firstNonBlank(actorKind, "SYSTEM");
            String eventOutcome = normalizeOutcome(outcome);
            Map<String, Object> safeAfter = redact(details);
            Map<String, Object> safeBefore = extractState(details, "before");
            if (safeBefore.isEmpty()) {
                safeBefore = Map.of();
            }
            Map<String, Object> safeAfterState = extractState(details, "after");
            if (!safeAfterState.isEmpty()) {
                safeAfter = safeAfterState;
            }
            String currentHash = hash(previous.hash, actorId, actionCode, eventOutcome, occurredAt, safeAfter);

            Map<String, Object> data = new LinkedHashMap<>();
            data.put("actor_id", actorId);
            data.put("actor_role", actorRole);
            data.put("ip_address", sourceIp == null ? "" : sourceIp);
            data.put("action", firstNonBlank(actionCode, "UNKNOWN"));
            data.put("entity_type", entityType);
            data.put("entity_id", entityId);
            data.put("before_state", safeBefore);
            data.put("after_state", safeAfter);
            if (reasonCode != null && !reasonCode.isBlank()) {
                data.put("change_reason", reasonCode);
            }
            data.put("outcome", eventOutcome);
            data.put("sequence", sequence);
            if (correlationId != null && !correlationId.isBlank()) {
                data.put("requestId", correlationId);
            }
            data.put("prev_entity_hash", previous.hash);
            data.put("current_entity_hash", currentHash);

            Map<String, Object> envelope = new LinkedHashMap<>();
            envelope.put("specversion", "1.0");
            envelope.put("id", auditId.toString());
            envelope.put("source", SOURCE);
            envelope.put("type", EVENT_TYPE);
            envelope.put("subject", "entity:" + entityType.toLowerCase(Locale.ROOT) + ":" + entityId);
            envelope.put("time", occurredAt.withOffsetSameInstant(ZoneOffset.UTC).format(TIME_FORMAT));
            envelope.put("datacontenttype", "application/json");
            envelope.put("traceparent", traceparent());
            envelope.put("data", data);

            OutboxEventRow row = new OutboxEventRow();
            row.setEventId(auditId);
            row.setAggregateType(AGGREGATE_TYPE);
            row.setAggregateId(entityId);
            row.setEventType(EVENT_TYPE);
            row.setSchemaVersion(1);
            row.setPartitionKey(entityId);
            row.setPayload(objectMapper.writeValueAsString(envelope));
            row.setDeliveryStatus("PENDING");
            row.setAttemptCount(0);
            row.setNextAttemptAt(occurredAt);
            row.setOccurredAt(occurredAt);
            outboxEventMapper.insert(row);
            return auditId;
        } catch (Exception ex) {
            log.error("Failed to append audit event to the identity outbox for action {}", actionCode, ex);
            return null;
        }
    }

    private ChainPoint latestChainPoint(String entityId) {
        try {
            String payload = outboxEventMapper.findLatestAuditPayload(entityId);
            if (payload == null || payload.isBlank()) {
                return new ChainPoint(0L, ZERO_HASH);
            }
            Map<String, Object> envelope = objectMapper.readValue(payload, new TypeReference<>() {
            });
            Object dataNode = envelope.get("data");
            if (!(dataNode instanceof Map<?, ?> data)) {
                return new ChainPoint(0L, ZERO_HASH);
            }
            long sequence = data.get("sequence") instanceof Number number ? number.longValue() : 0L;
            Object hash = data.get("current_entity_hash");
            String current = hash instanceof String text && !text.isBlank() ? text : ZERO_HASH;
            return new ChainPoint(sequence, current);
        } catch (Exception ex) {
            log.warn("Could not read the previous audit hash for entity {}, starting a new chain", entityId, ex);
            return new ChainPoint(0L, ZERO_HASH);
        }
    }

    private String hash(String previous, String actor, String action, String outcome,
                        OffsetDateTime occurredAt, Map<String, Object> after) throws NoSuchAlgorithmException {
        String material = previous + "|" + actor + "|" + action + "|" + outcome + "|"
                + occurredAt.withOffsetSameInstant(ZoneOffset.UTC) + "|" + objectMapper.valueToTree(after);
        MessageDigest digest = MessageDigest.getInstance("SHA-256");
        return HexFormat.of().formatHex(digest.digest(material.getBytes(StandardCharsets.UTF_8)));
    }

    private Map<String, Object> extractState(Map<String, Object> details, String key) {
        if (details == null) {
            return Map.of();
        }
        Object value = details.get(key);
        if (!(value instanceof Map<?, ?> map)) {
            return Map.of();
        }
        Map<String, Object> result = redact(map);
        return result.isEmpty() ? Map.of() : result;
    }

    /** Keeps only non-PII scalars/maps so identifiers and approved fields survive. */
    @SuppressWarnings("unchecked")
    Map<String, Object> redact(Map<?, ?> input) {
        Map<String, Object> out = new LinkedHashMap<>();
        if (input == null) {
            return out;
        }
        for (Map.Entry<?, ?> entry : input.entrySet()) {
            if (entry.getKey() == null) {
                continue;
            }
            String key = entry.getKey().toString();
            if (PII_KEYS.contains(key.toLowerCase(Locale.ROOT))) {
                continue;
            }
            Object sanitized = sanitizeValue(entry.getValue(), 0);
            if (sanitized != null) {
                out.put(key, sanitized);
            }
        }
        return out;
    }

    private Object sanitizeValue(Object value, int depth) {
        if (value == null || depth > MAX_DEPTH) {
            return null;
        }
        if (value instanceof String text) {
            if (text.isBlank() || text.contains("@")) {
                return null;
            }
            return text;
        }
        if (value instanceof Number || value instanceof Boolean) {
            return value;
        }
        if (value instanceof Map<?, ?> map) {
            Map<String, Object> out = redact(map);
            return out.isEmpty() ? null : out;
        }
        if (value instanceof Iterable<?> iterable) {
            List<Object> out = new ArrayList<>();
            for (Object item : iterable) {
                Object sanitized = sanitizeValue(item, depth + 1);
                if (sanitized != null) {
                    out.add(sanitized);
                }
            }
            return out.isEmpty() ? null : out;
        }
        return null;
    }

    private static String normalizeOutcome(String outcome) {
        if (outcome == null) {
            return "SUCCESS";
        }
        return switch (outcome.toUpperCase(Locale.ROOT)) {
            case "DENIED" -> "DENIED";
            case "FAILURE", "FAILED", "ERROR" -> "FAILED";
            default -> "SUCCESS";
        };
    }

    private static String normalizeEntityType(String targetType) {
        return targetType == null || targetType.isBlank()
                ? "AUTH"
                : targetType.trim().toUpperCase(Locale.ROOT);
    }

    private static String firstNonBlank(String... values) {
        for (String value : values) {
            if (value != null && !value.isBlank()) {
                return value;
            }
        }
        return null;
    }

    private static String traceparent() {
        String traceId = UUID.randomUUID().toString().replace("-", "");
        String spanId = UUID.randomUUID().toString().replace("-", "").substring(0, 16);
        return "00-" + traceId + "-" + spanId + "-01";
    }

    private record ChainPoint(long sequence, String hash) {
    }
}
