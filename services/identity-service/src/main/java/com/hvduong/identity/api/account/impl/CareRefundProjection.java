package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.JsonNode;

import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.Set;

/** Closed relay boundary for the Care refund obligation: no bank, beneficiary or customer data. */
final class CareRefundProjection {
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private static final Set<String> STATUSES = Set.of("NOT_REQUIRED", "PENDING_APPROVAL", "APPROVED", "REQUESTED", "PROCESSING", "SUCCEEDED", "FAILED");
    private static final Set<String> OPTIONAL = Set.of("failure_code", "order_refund_id", "requested_at", "completed_at");
    private CareRefundProjection() {}

    static boolean valid(JsonNode envelope, String caseID) {
        if (envelope == null || !envelope.isObject() || envelope.size() != 1 || !envelope.has("data")) return false;
        var data = envelope.path("data");
        if (!data.isObject()) return false;
        var names = new java.util.HashSet<String>();
        data.fieldNames().forEachRemaining(names::add);
        for (String required : Set.of("case_id", "decision_id", "status", "amount_minor", "currency", "attempts", "history")) if (!names.remove(required)) return false;
        if (!OPTIONAL.containsAll(names)) return false;
        if (!data.path("case_id").asText().equals(caseID) || !id(data.path("decision_id"))
                || !STATUSES.contains(data.path("status").asText()) || !integer(data.path("amount_minor"), 0)
                || !data.path("currency").asText().matches("[A-Z]{3}") || !integer(data.path("attempts"), 0)) return false;
        if (data.has("failure_code") && !data.path("failure_code").asText().matches("[A-Z][A-Z0-9_]{0,63}")) return false;
        if (data.has("order_refund_id") && !(data.path("order_refund_id").isTextual() && data.path("order_refund_id").asText().matches("[A-Za-z0-9_-]{1,64}"))) return false;
        for (String field : OPTIONAL) if ((field.endsWith("_at")) && data.has(field) && !time(data.path(field))) return false;
        var history = data.path("history");
        if (!history.isArray() || history.size() > 100) return false;
        for (var item : history) {
            var fields = new java.util.HashSet<String>();
            item.fieldNames().forEachRemaining(fields::add);
            if (!item.isObject() || !Set.of("from", "to", "created_at").containsAll(fields) || !fields.contains("to") || !fields.contains("created_at")
                    || !STATUSES.contains(item.path("to").asText()) || item.has("from") && !STATUSES.contains(item.path("from").asText())
                    || !time(item.path("created_at"))) return false;
        }
        return true;
    }

    private static boolean id(JsonNode node) { return node.isTextual() && node.asText().matches(ID); }
    private static boolean integer(JsonNode node, long minimum) { return node.isIntegralNumber() && node.canConvertToLong() && node.longValue() >= minimum; }
    private static boolean time(JsonNode node) {
        if (!node.isTextual() || node.asText().length() > 64) return false;
        try { return !OffsetDateTime.parse(node.asText()).toInstant().isAfter(Instant.now().plusSeconds(60)); }
        catch (DateTimeParseException ex) { return false; }
    }
}
