package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import java.time.OffsetDateTime;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import static com.hvduong.identity.api.account.impl.ReturnGoodsPayload.*;

/** Physical observations only; no safety, stock release or refund authority. */
final class ReturnExaminationPayload {
    private ReturnExaminationPayload() {}

    static Map<String, List<Integer>> quantities(JsonNode lines) {
        if (!lines.isArray() || lines.isEmpty() || lines.size() > 50) return null;
        Map<String, List<Integer>> counts = new HashMap<>(); boolean positive = false;
        for (JsonNode line : lines) {
            if (!fields(line, "case_line_id", "intact_quantity", "damaged_quantity", "undetermined_quantity")
                    || !id(line.path("case_line_id")) || !integer(line.path("intact_quantity"), 0)
                    || !integer(line.path("damaged_quantity"), 0) || !integer(line.path("undetermined_quantity"), 0)) return null;
            int intact = line.path("intact_quantity").intValue(), damaged = line.path("damaged_quantity").intValue(), unknown = line.path("undetermined_quantity").intValue();
            long sum = (long) intact + damaged + unknown;
            if (sum > Integer.MAX_VALUE || counts.put(line.path("case_line_id").asText(), List.of(intact, damaged, unknown)) != null) return null;
            positive |= sum > 0;
        }
        return positive ? counts : null;
    }

    static boolean command(JsonNode n) {
        return fields(n, "scope_hash", "goods_receipt_id", "lines", "reason")
                && n.path("scope_hash").isTextual() && n.path("scope_hash").asText().matches("[0-9a-f]{64}")
                && id(n.path("goods_receipt_id")) && text(n.path("reason"), 1000) && quantities(n.path("lines")) != null;
    }

    static boolean examination(JsonNode n, String request, String warehouse) {
        return fields(n, "contract_version", "inspection_id", "request_id", "goods_receipt_id", "case_id", "decision_id", "decision_version",
                "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id", "inspected_by", "status", "disposition", "revision", "lines", "recorded_at")
                && n.path("contract_version").asText().equals("inventory-return-examination.v1")
                && n.path("request_id").asText().equals(request) && id(n.path("inspection_id")) && id(n.path("goods_receipt_id"))
                && id(n.path("case_id")) && id(n.path("decision_id")) && integer(n.path("decision_version"), 1)
                && id(n.path("order_id")) && id(n.path("reverse_shipment_id")) && id(n.path("inspected_by"))
                && n.path("warehouse_id").asText().equals(warehouse) && n.path("scope_hash").isTextual() && n.path("scope_hash").asText().matches("[0-9a-f]{64}")
                && n.path("status").asText().equals("RECORDED_PENDING_DISPOSITION") && n.path("disposition").asText().equals("QUARANTINE")
                && integer(n.path("revision"), 1) && n.path("revision").intValue() == 1 && time(n.path("recorded_at")) && quantities(n.path("lines")) != null;
    }

    static boolean recorded(JsonNode n, String request, String warehouse, String actor, JsonNode command) {
        return examination(n, request, warehouse) && n.path("inspected_by").asText().equals(actor)
                && n.path("scope_hash").equals(command.path("scope_hash")) && n.path("goods_receipt_id").equals(command.path("goods_receipt_id"))
                && quantities(n.path("lines")).equals(quantities(command.path("lines")));
    }

    static boolean context(JsonNode n, String request, String warehouse) {
        if (!n.isObject() || n.size() != 6 || !n.has("examination") || !n.hasNonNull("goods_receipt")
                || !n.path("contract_version").asText().equals("inventory-return-examination-context.v1")) return false;
        // Reuse the custody validator without relaxing its original closed wire type.
        ObjectNode custody = ((ObjectNode) n).deepCopy();
        custody.remove("examination"); custody.set("receipt", custody.remove("goods_receipt"));
        custody.put("contract_version", "inventory-return-goods-context.v1");
        if (!ReturnGoodsPayload.context(custody, request, warehouse)) return false;
        JsonNode result = n.path("examination"), receipt = n.path("goods_receipt");
        if (result.isNull()) return true;
        if (!examination(result, request, warehouse) || !result.path("goods_receipt_id").equals(receipt.path("receipt_id"))) return false;
        for (String f : Set.of("request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "warehouse_id"))
            if (!result.path(f).equals(receipt.path(f))) return false;
        if (OffsetDateTime.parse(result.path("recorded_at").asText()).toInstant().isBefore(OffsetDateTime.parse(receipt.path("received_at").asText()).toInstant())) return false;
        Map<String, List<Integer>> counts = quantities(result.path("lines"));
        Map<String, Integer> received = ReturnGoodsPayload.quantities(receipt.path("lines"));
        return counts.keySet().equals(received.keySet()) && counts.entrySet().stream()
                .allMatch(e -> e.getValue().stream().mapToLong(Integer::longValue).sum() == received.get(e.getKey()));
    }
}
