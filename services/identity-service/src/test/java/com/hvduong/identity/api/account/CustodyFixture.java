package com.hvduong.identity.api.account;

final class CustodyFixture {
    private CustodyFixture() { }
    static String payload(String caseID, String decisionID, boolean received) {
        String receipt = received ? """
            {"receipt_id":"55555555-5555-4555-8555-555555555555","warehouse_id":"66666666-6666-4666-8666-666666666666",
            "status":"RECEIVED_PENDING_INSPECTION","revision":1,"received_at":"2026-01-02T00:00:00Z",
            "lines":[{"case_line_id":"77777777-7777-4777-8777-777777777777","received_quantity":1}]}
            """ : "null";
        return """
            {"data":{"contract_version":"inventory-return-custody.v1","registration":{
            "contract_version":"inventory-return-inspection-receipt.v1","request_id":"88888888-8888-4888-8888-888888888888",
            "case_id":"%s","decision_id":"%s","decision_version":1,
            "order_id":"33333333-3333-4333-8333-333333333333","reverse_shipment_id":"44444444-4444-4444-8444-444444444444",
            "scope_hash":"%s","status":"REQUESTED","revision":1,"created_at":"2026-01-01T00:00:00Z"},"receipt":%s}}
            """.formatted(caseID,decisionID,"a".repeat(64),receipt);
    }
}
