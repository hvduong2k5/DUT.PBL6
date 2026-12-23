package com.hvduong.marketing;

import static org.assertj.core.api.Assertions.assertThat;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class AuditEventWriterTest {
    private final ObjectMapper json = new ObjectMapper();

    private AuditEventWriter writer() {
        return new AuditEventWriter(null, json);
    }

    private AuditEventWriter.Entry entry(Map<String, Object> after) {
        return new AuditEventWriter.Entry(UUID.randomUUID(), "MARKETING_CAMPAIGN",
                UUID.randomUUID(), "MARKETING_APPROVE", "request-1", "SUCCESS",
                "BUDGET_APPROVED", after, Instant.parse("2026-12-23T03:00:00Z"));
    }

    @Test
    void eventMatchesSharedSchemaAndRedactsPII() throws Exception {
        Map<String, Object> after = new LinkedHashMap<>();
        after.put("campaign_id", UUID.randomUUID().toString());
        after.put("from_state", "IN_REVIEW");
        after.put("to_state", "APPROVED");
        after.put("revision_version", 4);
        after.put("approved_budget_vnd", 1_000_000);
        after.put("owner_name", "Nguyen Van A");
        after.put("email", "owner@example.com");
        after.put("phone", "0909123456");
        after.put("address", "123 Secret Street");
        after.put("evidence_url", "https://minio.local/private/file?signature=secret");
        var entry = entry(after);
        String previous = AuditEventWriter.ZERO_HASH;
        Map<String, Object> redacted = writer().redactObject(after);
        String current = writer().chainHash(previous, entry, 7, redacted);
        Map<String, Object> event = writer().build(entry, UUID.randomUUID(), 7, previous, current, redacted);

        JsonNode schema = json.readTree(Files.readString(
                Path.of("../../packages/events/schemas/audit/v1/audit_record.event.json")));
        validate(json.valueToTree(event), schema, "$");

        String encoded = json.writeValueAsString(event);
        for (String pii : List.of("Nguyen Van A", "owner@example.com", "0909123456",
                "123 Secret Street", "signature=secret")) {
            assertThat(encoded).doesNotContain(pii);
        }
        assertThat(event.get("type")).isEqualTo("vn.omama.audit.record.v1");
        assertThat(redacted).containsEntry("to_state", "APPROVED")
                .containsEntry("approved_budget_vnd", 1_000_000);
    }

    @Test
    void chainBindsPreviousHashAndState() {
        var entry = entry(Map.of("to_state", "APPROVED"));
        String first = writer().chainHash(AuditEventWriter.ZERO_HASH, entry, 1, Map.of("to_state", "APPROVED"));
        String second = writer().chainHash(first, entry, 2, Map.of("to_state", "REJECTED"));
        assertThat(first).isNotEqualTo(second);
        assertThat(writer().chainHash(first, entry, 2, Map.of("to_state", "REJECTED"))).isEqualTo(second);
        assertThat(writer().chainHash(first, entry, 2, Map.of("to_state", "APPROVED"))).isNotEqualTo(second);
    }

    /** Walks required/properties/type/enum/pattern from the shared schema. */
    private void validate(JsonNode value, JsonNode schema, String pointer) {
        if (schema.has("enum")) {
            boolean matched = false;
            for (JsonNode allowed : schema.get("enum")) {
                matched = matched || allowed.equals(value);
            }
            assertThat(matched).as(pointer + " enum").isTrue();
        }
        if (schema.has("type")) {
            String type = schema.get("type").asText();
            boolean valid = switch (type) {
                case "object" -> value.isObject();
                case "array" -> value.isArray();
                case "string" -> value.isTextual();
                case "integer" -> value.isIntegralNumber();
                case "number" -> value.isNumber();
                case "boolean" -> value.isBoolean();
                default -> false;
            };
            assertThat(valid).as(pointer + " type " + type).isTrue();
        }
        if (schema.has("pattern") && value.isTextual()) {
            assertThat(value.asText().matches(schema.get("pattern").asText()))
                    .as(pointer + " pattern").isTrue();
        }
        if (!value.isObject()) {
            return;
        }
        for (JsonNode required : schema.path("required")) {
            assertThat(value.has(required.asText()))
                    .as(pointer + " required " + required.asText()).isTrue();
        }
        schema.path("properties").fields().forEachRemaining(field -> {
            if (value.has(field.getKey())) {
                validate(value.get(field.getKey()), field.getValue(), pointer + "." + field.getKey());
            }
        });
    }
}
