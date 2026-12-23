package com.hvduong.catalog.infrastructure.outbox;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.hvduong.catalog.repository.mybatis.OutboxEventMapper;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import java.util.regex.Pattern;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.kafka.core.KafkaTemplate;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

class CatalogAuditEventWriterTest {

  private static final Path SHARED_SCHEMA =
      Path.of(
          "..", "..", "packages", "events", "schemas", "audit", "v1", "audit_record.event.json");
  private static final ObjectMapper JSON = new ObjectMapper();

  private CatalogOutboxWriter outboxWriter;
  private OutboxEventMapper outboxMapper;
  private CatalogAuditEventWriter writer;

  @BeforeEach
  void setUp() {
    outboxWriter = mock(CatalogOutboxWriter.class);
    outboxMapper = mock(OutboxEventMapper.class);
    writer = new CatalogAuditEventWriter(outboxWriter, outboxMapper, JSON);
  }

  @SuppressWarnings("unchecked")
  @Test
  void recordWritesSchemaValidRedactedAuditData() throws Exception {
    when(outboxMapper.findLatestAuditPayload(anyString())).thenReturn(null);
    Map<String, Object> before = new LinkedHashMap<>();
    before.put("name", "Old Name");
    before.put("status", "DRAFT");
    Map<String, Object> after = new LinkedHashMap<>();
    after.put("email", "user@example.com");
    after.put("phone_number", "0909123456");
    after.put("address", "123 Secret Street");
    after.put("status", "APPROVED");

    writer.record(
        "actor-1",
        "EMPLOYEE",
        "CATALOG_PRODUCT_APPROVE",
        "PRODUCT",
        "product-1",
        before,
        after,
        "Reviewed by manager",
        "SUCCESS");

    Map<String, Object> data = capturedData();
    Map<String, Object> properties = (Map<String, Object>) schema().get("properties");
    validateAgainstSharedSchema(data, (Map<String, Object>) properties.get("data"));
    assertThat(data.get("actor_id")).isEqualTo("actor-1");
    assertThat(data.get("entity_id")).isEqualTo("product-1");
    assertThat(data.get("entity_type")).isEqualTo("PRODUCT");
    assertThat(data.get("sequence")).isEqualTo(1L);
    assertThat(data.get("prev_entity_hash")).isEqualTo("0".repeat(64));
    assertThat((String) data.get("current_entity_hash"))
        .matches(Pattern.compile("^[a-fA-F0-9]{64}$"));

    String serialized = JSON.writeValueAsString(data);
    assertThat(serialized)
        .doesNotContain("user@example.com", "0909123456", "123 Secret Street", "Old Name");
    assertThat(serialized).contains("APPROVED");
  }

  @Test
  void recordContinuesTheEntityHashChain() {
    String previous = "a".repeat(64);
    when(outboxMapper.findLatestAuditPayload(anyString()))
        .thenReturn("{\"sequence\":3,\"current_entity_hash\":\"" + previous + "\"}");

    writer.record(
        "actor-1",
        "EMPLOYEE",
        "CATALOG_PRICE_CHANGE",
        "SKU",
        "sku-1",
        Map.of(),
        Map.of("price_revision", 2L),
        null,
        "SUCCESS");

    Map<String, Object> data = capturedData();
    assertThat(data.get("sequence")).isEqualTo(4L);
    assertThat(data.get("prev_entity_hash")).isEqualTo(previous);
    assertThat(data.get("current_entity_hash")).isNotEqualTo(previous);
  }

  @Test
  void serializeCloudEventWrapsAuditDataInTheSharedEnvelope() throws Exception {
    CatalogOutboxPublisher publisher =
        new CatalogOutboxPublisher(mock(OutboxEventMapper.class), mock(KafkaTemplate.class), JSON);
    Map<String, Object> data = new LinkedHashMap<>();
    data.put("actor_id", "actor-1");
    data.put("actor_role", "EMPLOYEE");
    data.put("ip_address", "");
    data.put("action", "CATALOG_PRODUCT_APPROVE");
    data.put("entity_type", "PRODUCT");
    data.put("entity_id", "product-1");
    data.put("before_state", Map.of());
    data.put("after_state", Map.of("status", "APPROVED"));
    data.put("outcome", "SUCCESS");
    data.put("sequence", 1L);
    data.put("prev_entity_hash", "0".repeat(64));
    data.put("current_entity_hash", "b".repeat(64));
    UUID rowId = UUID.randomUUID();
    OutboxRow row =
        new OutboxRow(
            rowId,
            "AUDIT",
            "product-1",
            CatalogAuditEventWriter.EVENT_TYPE,
            1,
            JSON.writeValueAsString(data),
            Instant.now());

    JsonNode event = JSON.readTree(publisher.serializeCloudEvent(row));

    validateAgainstSharedSchema(JSON.convertValue(event, Map.class), schema());
    assertThat(event.get("type").asText()).isEqualTo("vn.omama.audit.record.v1");
    assertThat(event.get("id").asText()).isEqualTo(rowId.toString());
    assertThat(event.get("subject").asText()).contains("product-1");
    assertThat(event.get("data").get("entity_id").asText()).isEqualTo("product-1");
  }

  @SuppressWarnings("unchecked")
  private Map<String, Object> capturedData() {
    ArgumentCaptor<Object> captor = ArgumentCaptor.forClass(Object.class);
    verify(outboxWriter)
        .enqueue(
            eq("AUDIT"), anyString(), eq(CatalogAuditEventWriter.EVENT_TYPE), captor.capture());
    return (Map<String, Object>) captor.getValue();
  }

  private static Map<String, Object> schema() throws Exception {
    return JSON.readValue(Files.readString(SHARED_SCHEMA), Map.class);
  }

  /** Walks required/properties/type/enum/pattern of the shared draft-07 schema. */
  static void validateAgainstSharedSchema(Object value, Map<String, Object> schema) {
    if (schema.containsKey("enum")) {
      @SuppressWarnings("unchecked")
      Iterable<Object> allowed = (Iterable<Object>) schema.get("enum");
      assertThat(allowed).as("enum for %s", value).contains(value);
    }
    if (schema.get("type") instanceof String type) {
      boolean valid =
          switch (type) {
            case "object" -> value instanceof Map;
            case "array" -> value instanceof Iterable;
            case "string" -> value instanceof String;
            case "integer" -> value instanceof Integer || value instanceof Long;
            case "number" -> value instanceof Number;
            case "boolean" -> value instanceof Boolean;
            default -> true;
          };
      assertThat(valid).as("type %s for %s", type, value).isTrue();
    }
    if (schema.get("pattern") instanceof String pattern && value instanceof String text) {
      assertThat(text).matches(Pattern.compile(pattern));
    }
    if (value instanceof Map<?, ?> object) {
      Object required = schema.get("required");
      if (required instanceof Iterable<?> names) {
        for (Object name : names) {
          assertThat(object.containsKey(name)).as("required property %s", name).isTrue();
        }
      }
      Object properties = schema.get("properties");
      if (properties instanceof Map<?, ?> propertyMap) {
        propertyMap.forEach(
            (name, child) -> {
              if (object.containsKey(name)) {
                validateAgainstSharedSchema(object.get(name), (Map<String, Object>) child);
              }
            });
      }
    }
  }
}
