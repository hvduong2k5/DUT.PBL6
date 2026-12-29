package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.HashSet;
import java.util.Set;

/** Fail closed before a private provider response crosses the customer boundary. */
final class CustomerReturnOptions {
    private static final ObjectMapper JSON = new ObjectMapper().enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION);
    private static final Set<String> FIELDS = Set.of("contract_version", "order_id", "captured_at", "eligibility_expires_at",
            "resolution", "max_requested_lines", "max_evidence_files", "lines");
    private static final Set<String> LINE_FIELDS = Set.of("order_line_id", "sku", "product_name", "purchased_quantity", "order_reported_available_quantity");
    private CustomerReturnOptions() {}

    static boolean valid(byte[] bytes, String orderId) {
        try (var parser = JSON.createParser(bytes)) {
            JsonNode root = JSON.readTree(parser);
            if (parser.nextToken() != null || !fields(root, Set.of("data"))) return false;
            var data = root.path("data");
            if (!fields(data, FIELDS) || !data.path("order_id").asText().equals(orderId)
                    || !data.path("contract_version").asText().equals("care-return-options.v1")
                    || !data.path("resolution").asText().equals("RETURN_AND_REFUND")
                    || !integer(data.path("max_requested_lines"), 50, 50)
                    || !integer(data.path("max_evidence_files"), 6, 6)
                    || !data.path("captured_at").isTextual() || !data.path("eligibility_expires_at").isTextual()
                    || !Instant.parse(data.path("eligibility_expires_at").textValue()).isAfter(Instant.parse(data.path("captured_at").textValue()))
                    || !data.path("lines").isArray() || data.path("lines").size() > 200) return false;
            var ids = new HashSet<String>();
            for (var line : data.path("lines")) {
                if (!fields(line, LINE_FIELDS) || !text(line.path("order_line_id"), 1, 100)
                        || !text(line.path("sku"), 0, 100) || !text(line.path("product_name"), 0, 255)
                        || !ids.add(line.path("order_line_id").textValue())
                        || !integer(line.path("purchased_quantity"), 1, 9007199254740991L)
                        || !integer(line.path("order_reported_available_quantity"), 1, line.path("purchased_quantity").longValue())) return false;
            }
            return true;
        } catch (IOException | DateTimeParseException | IllegalArgumentException ex) { return false; }
    }
    private static boolean fields(JsonNode node, Set<String> allowed) {
        if (node == null || !node.isObject() || node.size() != allowed.size()) return false;
        var names = node.fieldNames();
        while (names.hasNext()) if (!allowed.contains(names.next())) return false;
        return true;
    }
    private static boolean text(JsonNode node, int min, int max) {
        return node.isTextual() && node.textValue().length() >= min && node.textValue().length() <= max;
    }
    private static boolean integer(JsonNode node, long min, long max) {
        return node.isIntegralNumber() && node.canConvertToLong() && node.longValue() >= min && node.longValue() <= max;
    }
}
