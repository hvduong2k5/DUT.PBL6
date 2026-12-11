package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.JsonNode;

import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/** Minimal closed relay boundary. Care, not Identity, owns approval/hash/audit authority. */
final class CareExaminationProjection {
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private CareExaminationProjection() {}

    static boolean valid(JsonNode envelope, String caseID) {
        if (!object(envelope, "data")) return false;
        var data = envelope.path("data");
        if (!object(data,"contract_version","approved_scope","scope_hash","observation")
                || !data.path("contract_version").asText().equals("care-return-examination-projection.v1")
                || !data.path("scope_hash").isTextual() || !data.path("scope_hash").asText().matches("[0-9a-f]{64}")) return false;
        var scope = data.path("approved_scope");
        if (!object(scope,"contract_version","case_id","decision_id","decision_version","order_id","reverse_shipment_id","lines")
                || !scope.path("contract_version").asText().equals("inventory-return-inspection-request.v1")
                || !scope.path("case_id").asText().equals(caseID)
                || !integer(scope.path("decision_version"),1)) return false;
        for (String field:List.of("case_id","decision_id","order_id","reverse_shipment_id")) if (!id(scope.path(field))) return false;
        var lines = scope.path("lines");
        if (!lines.isArray() || lines.isEmpty() || lines.size()>50) return false;
        var approved = new HashMap<String,Integer>();
        var orders = new HashSet<String>();
        for (var line:lines) {
            if (!object(line,"case_line_id","order_line_id","sku","approved_quantity") || !id(line.path("case_line_id"))
                    || !text(line.path("order_line_id"),true) || !text(line.path("sku"),false)
                    || !integer(line.path("approved_quantity"),1)
                    || approved.put(line.path("case_line_id").asText(),line.path("approved_quantity").intValue())!=null
                    || !orders.add(line.path("order_line_id").asText())) return false;
        }
        var observation = data.path("observation");
        if (observation.isNull()) return true;
        if (!object(observation,"inspection_id","request_id","goods_receipt_id","warehouse_id","status","disposition","revision","recorded_at","lines")
                || !observation.path("status").asText().equals("RECORDED_PENDING_DISPOSITION")
                || !observation.path("disposition").asText().equals("QUARANTINE")
                || !integer(observation.path("revision"),1) || observation.path("revision").intValue()!=1
                || !time(observation.path("recorded_at"))) return false;
        for (String field:List.of("inspection_id","request_id","goods_receipt_id","warehouse_id")) if (!id(observation.path(field))) return false;
        var counts = observation.path("lines");
        if (!counts.isArray() || counts.size()!=approved.size()) return false;
        Set<String> seen = new HashSet<>();
        boolean positive = false;
        for (var line:counts) {
            if (!object(line,"case_line_id","intact_quantity","damaged_quantity","undetermined_quantity") || !id(line.path("case_line_id"))) return false;
            String key = line.path("case_line_id").asText();
            if (!seen.add(key) || !approved.containsKey(key)) return false;
            long total = 0;
            for (String field:List.of("intact_quantity","damaged_quantity","undetermined_quantity")) {
                if (!integer(line.path(field),0)) return false;
                total += line.path(field).longValue();
            }
            if (total>approved.get(key)) return false;
            positive |= total>0;
        }
        return positive;
    }

    private static boolean object(JsonNode node,String... fields) {
        if (node==null || !node.isObject() || node.size()!=fields.length) return false;
        for (var field:fields) if (!node.has(field)) return false;
        return true;
    }
    private static boolean id(JsonNode node) { return node.isTextual() && node.asText().matches(ID); }
    private static boolean integer(JsonNode node,int minimum) { return node.isIntegralNumber() && node.canConvertToInt() && node.intValue()>=minimum; }
    private static boolean text(JsonNode node,boolean required) {
        if (!node.isTextual()) return false;
        String value=node.asText();
        if (value.getBytes(StandardCharsets.UTF_8).length>100 || value.indexOf(0)>=0 || required && (value.isEmpty() || !value.strip().equals(value))) return false;
        for (int i=0;i<value.length();i++) {
            char c=value.charAt(i);
            if (Character.isHighSurrogate(c)) { if (++i>=value.length() || !Character.isLowSurrogate(value.charAt(i))) return false; }
            else if (Character.isLowSurrogate(c)) return false;
        }
        return true;
    }
    private static boolean time(JsonNode node) {
        if (!node.isTextual() || node.asText().length()>64) return false;
        try { return !OffsetDateTime.parse(node.asText()).toInstant().isAfter(Instant.now().plusSeconds(60)); }
        catch (DateTimeParseException ex) { return false; }
    }
}
