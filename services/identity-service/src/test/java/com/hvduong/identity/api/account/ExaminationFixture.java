package com.hvduong.identity.api.account;

final class ExaminationFixture {
    private ExaminationFixture() {}
    static String payload(String caseID, boolean observed) {
        String observation = observed ? """
                {"inspection_id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
                 "request_id":"66666666-6666-4666-8666-666666666666",
                 "goods_receipt_id":"99999999-9999-4999-8999-999999999999",
                 "warehouse_id":"88888888-8888-4888-8888-888888888888",
                 "status":"RECORDED_PENDING_DISPOSITION","disposition":"QUARANTINE",
                 "revision":1,"recorded_at":"2026-01-01T00:00:00Z",
                 "lines":[{"case_line_id":"55555555-5555-4555-8555-555555555555",
                 "intact_quantity":1,"damaged_quantity":0,"undetermined_quantity":0}]}
                """ : "null";
        return """
                {"data":{"contract_version":"care-return-examination-projection.v1",
                "approved_scope":{"contract_version":"inventory-return-inspection-request.v1",
                "case_id":"%s","decision_id":"22222222-2222-4222-8222-222222222222",
                "decision_version":1,"order_id":"33333333-3333-4333-8333-333333333333",
                "reverse_shipment_id":"44444444-4444-4444-8444-444444444444",
                "lines":[{"case_line_id":"55555555-5555-4555-8555-555555555555",
                "order_line_id":"line-1","sku":"OCOP-TEST","approved_quantity":2}]},
                "scope_hash":"%s","observation":%s}}
                """.formatted(caseID,"a".repeat(64),observation);
    }
}
