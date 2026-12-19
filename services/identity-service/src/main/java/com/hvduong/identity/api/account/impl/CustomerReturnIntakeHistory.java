package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.HashSet;
import java.util.Set;

/** Closed owner-scoped local observations, never remote admission/refund proof. */
final class CustomerReturnIntakeHistory {
    private static final ObjectMapper JSON = new ObjectMapper().enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION);
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private CustomerReturnIntakeHistory() {}

    static boolean valid(byte[] bytes, String order, String after) {
        if (after == null || !order.matches(ID) || !after.isEmpty() && !after.matches(ID)) return false;
        try (var parser = JSON.createParser(bytes)) {
            JsonNode root = JSON.readTree(parser);
            if (parser.nextToken() != null || !fields(root, Set.of("data"))) return false;
            var data = root.path("data");
            if (!data.path("has_more").isBoolean()) return false;
            boolean more = data.path("has_more").booleanValue();
            var names = new HashSet<>(Set.of("contract_version", "order_id", "observed_at", "order_admission_state", "items", "has_more"));
            if (more) names.add("next_after_intake_id");
            if (!fields(data, names) || !data.path("order_id").asText().equals(order)
                    || !data.path("contract_version").asText().equals("care-customer-intakes.v1")
                    || !data.path("order_admission_state").asText().equals("NOT_QUERIED")
                    || !timestamp(data.path("observed_at")) || !data.path("items").isArray()
                    || data.path("items").size() > 50 || more && data.path("items").size() != 50) return false;
            String previous = after;
            for (var item : data.path("items")) {
                String state = item.path("local_state").asText();
                boolean committed = state.equals("CASE_COMMITTED");
                if (!Set.of("PENDING_LOCAL", "CASE_COMMITTED", "CANCELLED_LOCAL").contains(state)
                        || !fields(item, committed ? Set.of("intake_id", "created_at", "local_state", "case_id") : Set.of("intake_id", "created_at", "local_state"))
                        || !item.path("intake_id").isTextual() || !item.path("intake_id").textValue().matches(ID)
                        || item.path("intake_id").textValue().compareTo(previous) <= 0 || !timestamp(item.path("created_at"))
                        || committed && !item.path("case_id").equals(item.path("intake_id"))) return false;
                previous = item.path("intake_id").textValue();
            }
            return !more || data.path("next_after_intake_id").isTextual() && data.path("next_after_intake_id").textValue().equals(previous);
        } catch (IOException | DateTimeParseException | IllegalArgumentException ex) { return false; }
    }
    private static boolean fields(JsonNode node, Set<String> allowed) {
        if (node == null || !node.isObject() || node.size() != allowed.size()) return false;
        var names = node.fieldNames(); while (names.hasNext()) if (!allowed.contains(names.next())) return false;
        return true;
    }
    private static boolean timestamp(JsonNode node) {
        if (!node.isTextual()) return false;
        Instant.parse(node.textValue()); return true;
    }
}
