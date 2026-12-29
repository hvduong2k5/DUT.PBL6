package com.hvduong.identity.infrastructure.outbox;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.domain.entity.OutboxEventRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.OutboxEventMapper;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.nio.file.Files;
import java.nio.file.Path;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class AuditEventOutboxWriterTest {

    private static final Path SHARED_SCHEMA = Path.of(
            "..", "..", "packages", "events", "schemas", "audit", "v1", "audit_record.event.json");
    private static final Set<String> PII_MARKERS = Set.of(
            "user@example.com", "0909123456", "Full Name", "123 Secret Street");

    private final ObjectMapper objectMapper = new ObjectMapper();
    private OutboxEventMapper outboxMapper;
    private AuditEventOutboxWriter writer;
    private final UUID actor = UUID.randomUUID();
    private final UUID auditId = UUID.randomUUID();

    @BeforeEach
    void setUp() {
        outboxMapper = mock(OutboxEventMapper.class);
        writer = new AuditEventOutboxWriter(outboxMapper, objectMapper);
    }

    @Test
    void emittedEventMatchesSharedSchemaAndCarriesNoPii() throws Exception {
        when(outboxMapper.findLatestAuditPayload(anyString())).thenReturn(null);
        Map<String, Object> details = new LinkedHashMap<>();
        details.put("email", "user@example.com");
        details.put("phone", "0909123456");
        details.put("fullName", "Full Name");
        details.put("address", "123 Secret Street");
        details.put("reason", "ACCOUNT_SUSPENDED");
        details.put("before", Map.of("provisioningStatus", "ACTIVE"));
        details.put("after", Map.of("provisioningStatus", "SUSPENDED"));

        UUID returned = writer.append(auditId, OffsetDateTime.now(ZoneOffset.UTC), "EMPLOYEE", actor,
                "SUSPEND_ACCOUNT", "PRINCIPAL", actor.toString(), "SUCCESS", "Policy violation",
                "corr-1", "203.0.113.7", details);

        assertThat(returned).isEqualTo(auditId);
        OutboxEventRow row = capturedRow();
        assertThat(row.getEventId()).isEqualTo(auditId);
        assertThat(row.getEventType()).isEqualTo("vn.omama.audit.record.v1");
        assertThat(row.getAggregateType()).isEqualTo("AUDIT");
        assertThat(row.getPartitionKey()).isEqualTo(actor.toString());
        assertThat(row.getAggregateId()).isEqualTo(actor.toString());

        JsonNode event = objectMapper.readTree(row.getPayload());
        validateAgainstSharedSchema(event, objectMapper.readTree(Files.readString(SHARED_SCHEMA)));

        assertThat(event.path("data").path("actor_id").asText()).isEqualTo(actor.toString());
        assertThat(event.path("data").path("entity_id").asText()).isEqualTo(actor.toString());
        assertThat(event.path("data").path("outcome").asText()).isEqualTo("SUCCESS");
        assertThat(event.path("data").path("sequence").asLong()).isEqualTo(1L);
        assertThat(event.path("data").path("prev_entity_hash").asText()).isEqualTo("0".repeat(64));
        assertThat(event.path("data").path("after_state").path("provisioningStatus").asText())
                .isEqualTo("SUSPENDED");

        for (String marker : PII_MARKERS) {
            assertThat(row.getPayload()).doesNotContain(marker);
        }
    }

    @Test
    void continuesTheEntityHashChainFromTheLatestAuditEvent() throws Exception {
        String previousHash = "a".repeat(64);
        when(outboxMapper.findLatestAuditPayload(anyString())).thenReturn("""
                {"data":{"sequence":4,"current_entity_hash":"%s"}}
                """.formatted(previousHash));

        writer.append(UUID.randomUUID(), OffsetDateTime.now(ZoneOffset.UTC), "EMPLOYEE", actor,
                "IAM_ROLE_REVOKE", "IAM_ASSIGNMENT", actor.toString(), "SUCCESS", null, null, null,
                Map.of("roleId", UUID.randomUUID().toString()));

        JsonNode event = objectMapper.readTree(capturedRow().getPayload());
        assertThat(event.path("data").path("sequence").asLong()).isEqualTo(5L);
        assertThat(event.path("data").path("prev_entity_hash").asText()).isEqualTo(previousHash);
        assertThat(event.path("data").path("current_entity_hash").asText())
                .matches(Pattern.compile("^[a-fA-F0-9]{64}$"));
    }

    @Test
    void neverThrowsWhenTheOutboxInsertFails() {
        when(outboxMapper.findLatestAuditPayload(anyString())).thenReturn(null);
        org.mockito.Mockito.doThrow(new IllegalStateException("database down"))
                .when(outboxMapper).insert(org.mockito.ArgumentMatchers.any());

        UUID returned = writer.append(UUID.randomUUID(), OffsetDateTime.now(ZoneOffset.UTC), "ANONYMOUS",
                null, "LOGIN_FAILED", "AUTH", null, "FAILURE", null, null, null, Map.of());

        assertThat(returned).isNull();
    }

    @Test
    void routesAuditEventsToTheAuditTopic() {
        assertThat(AuditEventOutboxWriter.topicFor("vn.omama.audit.record.v1", "identity.events.v1", "audit.events.v1"))
                .isEqualTo("audit.events.v1");
        assertThat(AuditEventOutboxWriter.topicFor("identity.events.v1.UserSuspended", "identity.events.v1", "audit.events.v1"))
                .isEqualTo("identity.events.v1");
    }

    private OutboxEventRow capturedRow() {
        ArgumentCaptor<OutboxEventRow> captor = ArgumentCaptor.forClass(OutboxEventRow.class);
        verify(outboxMapper).insert(captor.capture());
        return captor.getValue();
    }

    /** Minimal draft-07 walker: required, properties, type, enum and pattern from the shared schema. */
    static void validateAgainstSharedSchema(JsonNode value, JsonNode schema) {
        if (schema.has("enum")) {
            boolean matched = false;
            for (JsonNode allowed : schema.get("enum")) {
                matched |= allowed.equals(value);
            }
            assertThat(matched).as("value %s is one of %s", value, schema.get("enum")).isTrue();
        }
        if (schema.has("type")) {
            String type = schema.get("type").asText();
            boolean ok = switch (type) {
                case "object" -> value.isObject();
                case "array" -> value.isArray();
                case "string" -> value.isTextual();
                case "integer" -> value.isIntegralNumber();
                case "number" -> value.isNumber();
                case "boolean" -> value.isBoolean();
                default -> true;
            };
            assertThat(ok).as("type %s for %s", type, value).isTrue();
        }
        if (schema.has("pattern")) {
            assertThat(value.asText()).matches(Pattern.compile(schema.get("pattern").asText()));
        }
        if (value.isObject()) {
            if (schema.has("required")) {
                for (JsonNode required : schema.get("required")) {
                    assertThat(value.has(required.asText()))
                            .as("required property %s", required.asText()).isTrue();
                }
            }
            JsonNode properties = schema.path("properties");
            properties.fieldNames().forEachRemaining(name -> {
                if (value.has(name)) {
                    validateAgainstSharedSchema(value.get(name), properties.get(name));
                }
            });
        }
    }
}
