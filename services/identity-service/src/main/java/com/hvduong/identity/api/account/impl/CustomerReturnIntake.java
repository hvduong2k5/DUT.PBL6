package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.HashSet;
import java.util.Set;

/** Validates without rewriting the original retry command or forwarding private fields. */
final class CustomerReturnIntake {
    private static final ObjectMapper JSON = new ObjectMapper().enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION);
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private CustomerReturnIntake() {}

    static String order(byte[] bytes) {
        try {
            var root = parse(bytes);
            if (!fields(root, Set.of("order_id", "requested_resolution", "reason_code", "customer_note", "lines", "evidence_file_ids"))
                    || !id(root.path("order_id")) || !root.path("requested_resolution").isTextual()
                    || !Set.of("RETURN_AND_REFUND", "EXCHANGE_SAME_SKU").contains(root.path("requested_resolution").textValue())
                    || !text(root.path("reason_code"), 50, true) || !text(root.path("customer_note"), 2000, false)
                    || !root.path("lines").isArray() || root.path("lines").isEmpty() || root.path("lines").size() > 50
                    || !root.path("evidence_file_ids").isArray() || root.path("evidence_file_ids").size() > 6) return null;
            var lines = new HashSet<String>();
            for (var line : root.path("lines")) {
                if (!fields(line, Set.of("order_line_id", "quantity")) || !text(line.path("order_line_id"), 100, true)
                        || !lines.add(line.path("order_line_id").textValue()) || !line.path("quantity").isIntegralNumber()
                        || !line.path("quantity").canConvertToInt() || line.path("quantity").intValue() < 1) return null;
            }
            var files = new HashSet<String>();
            for (var file : root.path("evidence_file_ids")) if (!id(file) || !files.add(file.textValue())) return null;
            return root.path("order_id").textValue();
        } catch (IOException | IllegalArgumentException ex) { return null; }
    }

    static boolean receipt(byte[] bytes, String order) {
        try {
            var root = parse(bytes);
            if (!fields(root, Set.of("data"))) return false;
            var data = root.path("data");
            if (!fields(data, Set.of("contract_version", "case_id", "order_id", "created_at"))
                    || !data.path("contract_version").isTextual() || !data.path("contract_version").textValue().equals("care-return-intake-receipt.v1")
                    || !id(data.path("case_id")) || !id(data.path("order_id")) || !data.path("order_id").textValue().equals(order)
                    || !data.path("created_at").isTextual()) return false;
            Instant.parse(data.path("created_at").textValue());
            return true;
        } catch (IOException | DateTimeParseException | IllegalArgumentException ex) { return false; }
    }

    private static JsonNode parse(byte[] bytes) throws IOException {
        if (bytes.length > 65536) throw new IOException("payload limit");
        String text = StandardCharsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT).decode(ByteBuffer.wrap(bytes)).toString();
        try (var parser = JSON.createParser(text)) {
            JsonNode value = JSON.readTree(parser);
            if (parser.nextToken() != null) throw new IOException("trailing JSON");
            return value;
        }
    }
    private static boolean id(JsonNode value) { return value.isTextual() && value.textValue().matches(ID); }
    private static boolean text(JsonNode value, int limit, boolean nonblank) {
        return value.isTextual() && value.textValue().indexOf(0) < 0
                && (!nonblank || !value.textValue().isBlank()) && value.textValue().getBytes(StandardCharsets.UTF_8).length <= limit;
    }
    private static boolean fields(JsonNode value, Set<String> names) {
        if (value == null || !value.isObject() || value.size() != names.size()) return false;
        var keys = value.fieldNames(); while (keys.hasNext()) if (!names.contains(keys.next())) return false;
        return true;
    }
}
