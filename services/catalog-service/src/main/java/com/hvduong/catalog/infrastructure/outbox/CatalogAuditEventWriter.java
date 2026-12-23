package com.hvduong.catalog.infrastructure.outbox;

import com.hvduong.catalog.repository.mybatis.OutboxEventMapper;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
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

import org.springframework.stereotype.Component;

import com.fasterxml.jackson.databind.ObjectMapper;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

/**
 * Writes the shared AuditRecordEvent ({@code vn.omama.audit.record.v1}) into the Catalog
 * transactional outbox. The event carries identifiers, the action, the outcome and redacted
 * before/after state only; the outbox row is written in the caller's business transaction.
 */
@Slf4j
@Component
@RequiredArgsConstructor
public class CatalogAuditEventWriter {

  public static final String EVENT_TYPE = "vn.omama.audit.record.v1";
  public static final String TOPIC = "audit.events.v1";
  private static final String AGGREGATE_TYPE = "AUDIT";
  private static final String ZERO_HASH = "0".repeat(64);
  private static final DateTimeFormatter TIME_FORMAT =
      DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ssXXX", Locale.ROOT);
  private static final Set<String> PII_KEYS =
      Set.of(
          "email",
          "mail",
          "phone",
          "phonenumber",
          "fullname",
          "name",
          "address",
          "subject",
          "idpsubject",
          "password",
          "token",
          "accesstoken",
          "refreshtoken",
          "secret",
          "signedurl",
          "url",
          "ipaddress",
          "ip");

  private final CatalogOutboxWriter outboxWriter;
  private final OutboxEventMapper outboxEventMapper;
  private final ObjectMapper objectMapper;

  /**
   * Records one audit event for a sensitive Catalog operation.
   *
   * @return the audit event id written to the outbox
   */
  public UUID record(
      String actorId,
      String actorRole,
      String action,
      String entityType,
      String entityId,
      Map<String, Object> beforeState,
      Map<String, Object> afterState,
      String reason,
      String outcome) {
    Instant occurredAt = Instant.now();
    String actor = blankTo(actorId, "SYSTEM");
    String entity = blankTo(entityId, "unknown");
    String type = blankTo(entityType, "CATALOG").toUpperCase(Locale.ROOT);
    ChainPoint previous = latestChainPoint(entity);
    long sequence = previous.sequence() + 1;
    Map<String, Object> before = redact(beforeState);
    Map<String, Object> after = redact(afterState);
    String currentHash = hash(previous.hash(), actor, action, entity, occurredAt, after);

    Map<String, Object> data = new LinkedHashMap<>();
    data.put("actor_id", actor);
    data.put("actor_role", blankTo(actorRole, "EMPLOYEE"));
    data.put("ip_address", "");
    data.put("action", blankTo(action, "UNKNOWN"));
    data.put("entity_type", type);
    data.put("entity_id", entity);
    data.put("before_state", before);
    data.put("after_state", after);
    if (reason != null && !reason.isBlank()) {
      data.put("change_reason", reason);
    }
    data.put("outcome", normalizeOutcome(outcome));
    data.put("sequence", sequence);
    data.put("prev_entity_hash", previous.hash());
    data.put("current_entity_hash", currentHash);

    UUID eventId = UUID.randomUUID();
    outboxWriter.enqueue(AGGREGATE_TYPE, entity, EVENT_TYPE, data);
    log.debug("Queued audit event {} for {} {} on {}", eventId, action, entity, occurredAt);
    return eventId;
  }

  private ChainPoint latestChainPoint(String entityId) {
    try {
      String payload = outboxEventMapper.findLatestAuditPayload(entityId);
      if (payload == null || payload.isBlank()) {
        return new ChainPoint(0L, ZERO_HASH);
      }
      Map<?, ?> data = objectMapper.readValue(payload, Map.class);
      Object sequenceValue = data.get("sequence");
      long sequence = sequenceValue instanceof Number number ? number.longValue() : 0L;
      Object hashValue = data.get("current_entity_hash");
      String hash = hashValue instanceof String text && !text.isBlank() ? text : ZERO_HASH;
      return new ChainPoint(sequence, hash);
    } catch (Exception exception) {
      log.warn("Could not read the previous audit hash for {}, starting a new chain", entityId);
      return new ChainPoint(0L, ZERO_HASH);
    }
  }

  private String hash(
      String previous,
      String actor,
      String action,
      String entity,
      Instant occurredAt,
      Map<String, Object> after) {
    String material =
        previous
            + "|"
            + actor
            + "|"
            + action
            + "|"
            + entity
            + "|"
            + occurredAt.atOffset(ZoneOffset.UTC).format(TIME_FORMAT)
            + "|"
            + after;
    try {
      MessageDigest digest = MessageDigest.getInstance("SHA-256");
      return HexFormat.of().formatHex(digest.digest(material.getBytes(StandardCharsets.UTF_8)));
    } catch (NoSuchAlgorithmException exception) {
      throw new IllegalStateException("SHA-256 is not available", exception);
    }
  }

  /** Keeps identifiers, statuses, counts and reason codes; drops personal data. */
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
      if (PII_KEYS.contains(normalizeKey(key))) {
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
    if (value == null || depth > 4) {
      return null;
    }
    if (value instanceof String text) {
      return text.isBlank() || text.contains("@") ? null : text;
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

  private static String normalizeKey(String key) {
    return key.toLowerCase(Locale.ROOT).replace("_", "").replace("-", "");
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

  private static String blankTo(String value, String fallback) {
    return value == null || value.isBlank() ? fallback : value.trim();
  }

  private record ChainPoint(long sequence, String hash) {}
}
