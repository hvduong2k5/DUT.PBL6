package com.hvduong.identity.api.account;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;

final class ReturnGoodsFixture {
    static final String REQUEST = "66666666-6666-4666-8666-666666666666";
    static final String WAREHOUSE = "88888888-8888-4888-8888-888888888888";
    static final String LINE = "55555555-5555-4555-8555-555555555555";
    static final String PATH = "/api/v1/admin/return-goods-api/requests/" + REQUEST + "/goods-receipt";
    static final String NATIVE = "/api/v1/admin/inventory/return-inspections/" + REQUEST + "/goods-receipt";
    static final String COMMAND = "{\"scope_hash\":\"" + "a".repeat(64) + "\",\"lines\":[{\"case_line_id\":\"" + LINE + "\",\"received_quantity\":1}],\"reason\":\"Original private reason\"}";
    private static final ObjectMapper JSON = new ObjectMapper();
    static ObjectNode registration() {
        return JSON.createObjectNode().put("contract_version", "inventory-return-inspection-receipt.v1").put("request_id", REQUEST)
                .put("case_id", "11111111-1111-4111-8111-111111111111").put("decision_id", "22222222-2222-4222-8222-222222222222")
                .put("decision_version", 1).put("order_id", "33333333-3333-4333-8333-333333333333")
                .put("reverse_shipment_id", "44444444-4444-4444-8444-444444444444").put("scope_hash", "a".repeat(64))
                .put("status", "REQUESTED").put("revision", 1).put("created_at", "2026-01-01T00:00:00Z");
    }
    static ObjectNode receipt(String actor) {
        ObjectNode n = registration(); n.remove("created_at");
        n.put("contract_version", "inventory-return-goods-receipt.v1").put("receipt_id", "99999999-9999-4999-8999-999999999999")
                .put("warehouse_id", WAREHOUSE).put("received_by", actor).put("status", "RECEIVED_PENDING_INSPECTION").put("received_at", "2026-01-01T01:00:00Z");
        n.putArray("lines").addObject().put("case_line_id", LINE).put("received_quantity", 1); return n;
    }
    static ObjectNode context(String actor, boolean received) {
        ObjectNode n = JSON.createObjectNode().put("contract_version", "inventory-return-goods-context.v1").put("warehouse_id", WAREHOUSE);
        n.set("registration", registration());
        n.putArray("approved_lines").addObject().put("case_line_id", LINE).put("order_line_id", "line-1").put("sku", "OCOP-TEST").put("approved_quantity", 2);
        if (received) n.set("receipt", receipt(actor)); else n.putNull("receipt"); return n;
    }
    static String envelope(ObjectNode data) { return JSON.createObjectNode().set("data", data).toString(); }
}
