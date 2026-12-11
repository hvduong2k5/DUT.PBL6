package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.JsonNode;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;

/** Closed Inventory v1 wire types. Inventory remains scope/hash and command authority. */
final class ReturnGoodsPayload {
    static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private ReturnGoodsPayload() {}
    static boolean fields(JsonNode n, String... fields) {
        if (n == null || !n.isObject() || n.size() != fields.length) return false;
        for (String field : fields) if (!n.hasNonNull(field)) return false;
        return true;
    }
    static boolean id(JsonNode n) { return n.isTextual() && n.asText().matches(ID); }
    static boolean integer(JsonNode n, int min) { return n.isIntegralNumber() && n.canConvertToInt() && n.intValue() >= min; }
    static boolean text(JsonNode n, int max) {
        return n.isTextual() && !n.asText().isBlank() && n.asText().equals(n.asText().strip())
                && !n.asText().contains("\0") && n.asText().getBytes(StandardCharsets.UTF_8).length <= max;
    }
    static boolean time(JsonNode n) {
        try { return n.isTextual() && !OffsetDateTime.parse(n.asText()).toInstant().isAfter(Instant.now().plusSeconds(60)); }
        catch (RuntimeException ex) { return false; }
    }
    static Map<String, Integer> quantities(JsonNode lines) {
        if (!lines.isArray() || lines.isEmpty() || lines.size() > 50) return null;
        Map<String, Integer> counts = new HashMap<>(); boolean positive = false;
        for (JsonNode line : lines) {
            if (!fields(line, "case_line_id", "received_quantity") || !id(line.path("case_line_id"))
                    || !integer(line.path("received_quantity"), 0)
                    || counts.put(line.path("case_line_id").asText(), line.path("received_quantity").intValue()) != null) return null;
            positive |= line.path("received_quantity").intValue() > 0;
        }
        return positive ? counts : null;
    }
    static boolean command(JsonNode n) {
        return fields(n, "scope_hash", "lines", "reason") && n.path("scope_hash").isTextual()
                && n.path("scope_hash").asText().matches("[0-9a-f]{64}") && text(n.path("reason"), 1000)
                && quantities(n.path("lines")) != null;
    }
    static boolean registration(JsonNode n, String request) {
        return fields(n, "contract_version", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "status", "revision", "created_at")
                && n.path("contract_version").asText().equals("inventory-return-inspection-receipt.v1")
                && n.path("request_id").asText().equals(request) && id(n.path("request_id")) && id(n.path("case_id"))
                && id(n.path("decision_id")) && id(n.path("order_id")) && id(n.path("reverse_shipment_id"))
                && integer(n.path("decision_version"), 1) && integer(n.path("revision"), 1) && n.path("revision").intValue() == 1
                && n.path("status").asText().equals("REQUESTED") && n.path("scope_hash").isTextual()
                && n.path("scope_hash").asText().matches("[0-9a-f]{64}") && time(n.path("created_at"));
    }
    static boolean receipt(JsonNode n, String request, String warehouse) {
        return fields(n, "contract_version", "receipt_id", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "received_by", "status", "revision", "lines", "received_at")
                && n.path("contract_version").asText().equals("inventory-return-goods-receipt.v1") && id(n.path("receipt_id"))
                && n.path("request_id").asText().equals(request) && id(n.path("case_id")) && id(n.path("decision_id"))
                && integer(n.path("decision_version"), 1) && id(n.path("order_id")) && id(n.path("reverse_shipment_id"))
                && n.path("scope_hash").isTextual() && n.path("scope_hash").asText().matches("[0-9a-f]{64}")
                && n.path("warehouse_id").asText().equals(warehouse) && id(n.path("received_by"))
                && n.path("status").asText().equals("RECEIVED_PENDING_INSPECTION") && integer(n.path("revision"), 1)
                && n.path("revision").intValue() == 1 && quantities(n.path("lines")) != null && time(n.path("received_at"));
    }
    static boolean context(JsonNode n, String request, String warehouse) {
        // receipt is the only nullable field.
        if (!n.isObject() || n.size() != 5 || !n.has("receipt") || !n.hasNonNull("registration") || !n.hasNonNull("approved_lines")
                || !n.path("contract_version").asText().equals("inventory-return-goods-context.v1")
                || !n.path("warehouse_id").asText().equals(warehouse) || !registration(n.path("registration"), request)) return false;
        JsonNode lines = n.path("approved_lines"); if (!lines.isArray() || lines.isEmpty() || lines.size() > 50) return false;
        Map<String, Integer> approved = new HashMap<>(); Set<String> orderLines = new HashSet<>();
        for (JsonNode l : lines) {
            if (!fields(l, "case_line_id", "order_line_id", "sku", "approved_quantity") || !id(l.path("case_line_id"))
                    || !text(l.path("order_line_id"), 100) || !l.path("sku").isTextual() || l.path("sku").asText().contains("\0")
                    || l.path("sku").asText().getBytes(StandardCharsets.UTF_8).length > 100 || !integer(l.path("approved_quantity"), 1)
                    || !orderLines.add(l.path("order_line_id").asText())
                    || approved.put(l.path("case_line_id").asText(), l.path("approved_quantity").intValue()) != null) return false;
        }
        JsonNode r = n.path("receipt"); if (r.isNull()) return true;
        if (!receipt(r, request, warehouse)) return false;
        for (String f : Set.of("request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash"))
            if (!r.path(f).equals(n.path("registration").path(f))) return false;
        if (OffsetDateTime.parse(r.path("received_at").asText()).toInstant().isBefore(OffsetDateTime.parse(n.path("registration").path("created_at").asText()).toInstant())) return false;
        Map<String, Integer> counts = quantities(r.path("lines"));
        return counts != null && counts.keySet().equals(approved.keySet()) && counts.entrySet().stream().allMatch(e -> e.getValue() <= approved.get(e.getKey()));
    }
}
