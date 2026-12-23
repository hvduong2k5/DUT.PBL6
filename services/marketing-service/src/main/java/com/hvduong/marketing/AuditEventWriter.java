package com.hvduong.marketing;

import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Component;

/**
 * Appends the shared AuditRecordEvent (vn.omama.audit.record.v1) to
 * audit_outbox. Callers are already inside their @Transactional command, so
 * the audit row commits or rolls back with the campaign change and the local
 * audit_entries row. This writer never opens its own connection.
 */
@Component
class AuditEventWriter {
    static final String EVENT_TYPE = "vn.omama.audit.record.v1";
    static final String TOPIC = "audit.events.v1";
    static final String SOURCE = "https://omama.vn/services/marketing-service";
    static final String ZERO_HASH = "0".repeat(64);

    private static final Set<String> PII_KEYS = Set.of(
            "email", "mail", "phone", "phonenumber", "fullname", "name", "address", "subject",
            "idpsubject", "password", "token", "accesstoken", "refreshtoken", "secret",
            "signedurl", "url", "ipaddress", "ip", "contact", "contactname");
    private static final SecureRandom RANDOM = new SecureRandom();

    record Entry(UUID entityId, String entityType, UUID actorId, String action, String requestId,
                 String outcome, String changeReason, Map<String, Object> afterState,
                 Instant occurredAt) {}

    private final JdbcClient jdbc;
    private final ObjectMapper json;

    AuditEventWriter(JdbcClient jdbc, ObjectMapper json) {
        this.jdbc = jdbc;
        this.json = json;
    }

    /** Writes one audit event and continues the per-entity SHA-256 chain. */
    void record(Entry entry) {
        UUID eventId = UUID.randomUUID();
        String previousHash = ZERO_HASH;
        long sequence = 1;
        var last = jdbc.sql("""
                SELECT payload::text FROM audit_outbox WHERE aggregate_id = :id
                ORDER BY created_at DESC, id DESC LIMIT 1
                """).param("id", entry.entityId()).query(String.class).optional();
        if (last.isPresent()) {
            try {
                var previous = json.readTree(last.get()).path("data");
                if (!previous.path("current_entity_hash").asText().isEmpty()) {
                    previousHash = previous.path("current_entity_hash").asText();
                    sequence = previous.path("sequence").asLong() + 1;
                }
            } catch (Exception ignored) {
                // A malformed predecessor must not silently reset evidence; the
                // chain restarts only when no readable hash exists.
            }
        }
        Map<String, Object> after = redactObject(entry.afterState());
        String currentHash = chainHash(previousHash, entry, sequence, after);
        Map<String, Object> event = build(entry, eventId, sequence, previousHash, currentHash, after);
        jdbc.sql("""
                INSERT INTO audit_outbox (id, aggregate_type, aggregate_id, event_type, topic,
                    partition_key, payload, created_at)
                VALUES (:id, 'AUDIT', :aggregate, :type, :topic, :key, CAST(:payload AS jsonb), :at)
                """).param("id", eventId).param("aggregate", entry.entityId())
                .param("type", EVENT_TYPE).param("topic", TOPIC)
                .param("key", entry.entityId().toString())
                .param("payload", encode(event))
                .param("at", entry.occurredAt().atOffset(java.time.ZoneOffset.UTC)).update();
    }

    Map<String, Object> build(Entry entry, UUID eventId, long sequence, String previousHash,
                              String currentHash, Map<String, Object> afterState) {
        Map<String, Object> data = new LinkedHashMap<>();
        data.put("actor_id", entry.actorId().toString());
        data.put("actor_role", "STAFF");
        data.put("ip_address", "");
        data.put("action", entry.action());
        data.put("entity_type", entry.entityType());
        data.put("entity_id", entry.entityId().toString());
        data.put("before_state", Map.of());
        data.put("after_state", afterState);
        data.put("outcome", entry.outcome() == null ? "SUCCESS" : entry.outcome());
        data.put("sequence", sequence);
        data.put("prev_entity_hash", previousHash);
        data.put("current_entity_hash", currentHash);
        if (entry.changeReason() != null && !entry.changeReason().isBlank()) {
            data.put("change_reason", entry.changeReason());
        }
        if (entry.requestId() != null && !entry.requestId().isBlank()) {
            data.put("requestId", entry.requestId());
        }
        Map<String, Object> event = new LinkedHashMap<>();
        event.put("specversion", "1.0");
        event.put("id", eventId.toString());
        event.put("source", SOURCE);
        event.put("type", EVENT_TYPE);
        event.put("subject", "entity:" + entry.entityType().toLowerCase(Locale.ROOT) + ":" + entry.entityId());
        event.put("time", entry.occurredAt().toString());
        event.put("datacontenttype", "application/json");
        event.put("traceparent", traceparent());
        event.put("data", data);
        return event;
    }

    String chainHash(String previous, Entry entry, long sequence, Map<String, Object> after) {
        String canonical;
        try {
            canonical = json.writeValueAsString(after);
        } catch (Exception error) {
            throw new IllegalStateException("Could not hash Marketing audit state", error);
        }
        String input = String.join("|", previous, entry.actorId().toString(), entry.action(),
                entry.entityId().toString(), Long.toString(sequence), entry.occurredAt().toString(), canonical);
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256")
                    .digest(input.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException error) {
            throw new IllegalStateException(error);
        }
    }

    /** Keeps identifiers, enums and counts; drops personal data and URLs. */
    Object redact(Object value, int depth) {
        if (value == null || depth > 4) {
            return null;
        }
        if (value instanceof String text) {
            if (text.isBlank() || text.contains("@") || text.matches("(?i)^https?://.*")) {
                return null;
            }
            return text;
        }
        if (value instanceof Number || value instanceof Boolean) {
            return value;
        }
        if (value instanceof Map<?, ?> map) {
            Map<String, Object> out = new LinkedHashMap<>();
            for (var item : map.entrySet()) {
                String key = String.valueOf(item.getKey());
                String normalized = key.toLowerCase(Locale.ROOT).replace("_", "").replace("-", "");
                if (PII_KEYS.contains(normalized) || normalized.endsWith("name")
                        || normalized.endsWith("email") || normalized.endsWith("phone")
                        || normalized.endsWith("address") || normalized.endsWith("url")) {
                    continue;
                }
                Object sanitized = redact(item.getValue(), depth + 1);
                if (sanitized != null) {
                    out.put(key, sanitized);
                }
            }
            return out.isEmpty() ? null : out;
        }
        if (value instanceof Iterable<?> items) {
            List<Object> out = new ArrayList<>();
            for (Object item : items) {
                Object sanitized = redact(item, depth + 1);
                if (sanitized != null) {
                    out.add(sanitized);
                }
            }
            return out.isEmpty() ? null : out;
        }
        return null;
    }

    @SuppressWarnings("unchecked")
    Map<String, Object> redactObject(Map<String, Object> value) {
        Object redacted = redact(value == null ? Map.of() : value, 0);
        return redacted instanceof Map<?, ?> map ? (Map<String, Object>) map : Map.of();
    }

    private String traceparent() {
        byte[] trace = new byte[16];
        byte[] span = new byte[8];
        RANDOM.nextBytes(trace);
        RANDOM.nextBytes(span);
        return "00-" + HexFormat.of().formatHex(trace) + "-" + HexFormat.of().formatHex(span) + "-01";
    }

    String encode(Object value) {
        try {
            return json.writeValueAsString(value);
        } catch (Exception error) {
            throw new IllegalStateException("Could not encode Marketing audit event", error);
        }
    }
}
