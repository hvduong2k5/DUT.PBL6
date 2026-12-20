package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.JsonNode;

import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.HashSet;

/** Closed relay boundary for Care's disposal attestations: quantities and times only. */
final class CareDisposalProjection {
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private CareDisposalProjection() {}

    static boolean valid(JsonNode envelope, String caseID) {
        if (!object(envelope, "data")) return false;
        var data = envelope.path("data");
        if (!object(data, "case_id", "completions") || !data.path("case_id").asText().equals(caseID)
                || !data.path("completions").isArray() || data.path("completions").size() > 100) return false;
        var proposals = new HashSet<String>();
        for (var completion : data.path("completions")) {
            if (!object(completion, "proposal_id", "inspection_id", "revision", "lines", "occurred_at", "observed_at")
                    || !id(completion.path("proposal_id")) || !id(completion.path("inspection_id"))
                    || !proposals.add(completion.path("proposal_id").asText())
                    || !integer(completion.path("revision"), 1)
                    || !time(completion.path("occurred_at")) || !time(completion.path("observed_at"))) return false;
            var lines = completion.path("lines");
            if (!lines.isArray() || lines.isEmpty() || lines.size() > 50) return false;
            var seen = new HashSet<String>();
            for (var line : lines) {
                if (!object(line, "case_line_id", "quantity") || !id(line.path("case_line_id"))
                        || !seen.add(line.path("case_line_id").asText()) || !integer(line.path("quantity"), 0)) return false;
            }
        }
        return true;
    }

    private static boolean object(JsonNode node, String... fields) {
        if (node == null || !node.isObject() || node.size() != fields.length) return false;
        for (var field : fields) if (!node.has(field)) return false;
        return true;
    }
    private static boolean id(JsonNode node) { return node.isTextual() && node.asText().matches(ID); }
    private static boolean integer(JsonNode node, int minimum) { return node.isIntegralNumber() && node.canConvertToInt() && node.intValue() >= minimum; }
    private static boolean time(JsonNode node) {
        if (!node.isTextual() || node.asText().length() > 64) return false;
        try { return !OffsetDateTime.parse(node.asText()).toInstant().isAfter(Instant.now().plusSeconds(60)); }
        catch (DateTimeParseException ex) { return false; }
    }
}
