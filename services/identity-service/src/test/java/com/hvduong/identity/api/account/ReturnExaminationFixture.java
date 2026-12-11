package com.hvduong.identity.api.account;

import com.fasterxml.jackson.databind.node.ObjectNode;
import java.util.List;
import static com.hvduong.identity.api.account.ReturnGoodsFixture.*;

final class ReturnExaminationFixture {
    static final String PATH = ReturnGoodsFixture.PATH.replace("goods-receipt", "examination");
    static final String NATIVE = ReturnGoodsFixture.NATIVE.replace("goods-receipt", "examination");
    static final String TRACE = "00-1234567890abcdef1234567890abcdef-1234567890abcdef-01";
    static final String COMMAND = "{\"scope_hash\":\"" + "a".repeat(64) + "\",\"goods_receipt_id\":\"99999999-9999-4999-8999-999999999999\",\"lines\":[{\"case_line_id\":\"" + LINE + "\",\"intact_quantity\":1,\"damaged_quantity\":0,\"undetermined_quantity\":0}],\"reason\":\"Original private reason\"}";
    private ReturnExaminationFixture() {}
    static ObjectNode examination(String actor) {
        ObjectNode n = receipt(actor); n.remove(List.of("received_at", "received_by", "receipt_id"));
        n.put("contract_version", "inventory-return-examination.v1").put("inspection_id", "77777777-7777-4777-8777-777777777777")
                .put("goods_receipt_id", "99999999-9999-4999-8999-999999999999").put("inspected_by", actor)
                .put("status", "RECORDED_PENDING_DISPOSITION").put("disposition", "QUARANTINE").put("recorded_at", "2026-01-01T02:00:00Z");
        n.putArray("lines").addObject().put("case_line_id", LINE).put("intact_quantity", 1).put("damaged_quantity", 0).put("undetermined_quantity", 0);
        return n;
    }
    static ObjectNode context(String actor, boolean inspected) {
        ObjectNode n = ReturnGoodsFixture.context(actor, true);
        n.put("contract_version", "inventory-return-examination-context.v1"); n.set("goods_receipt", n.remove("receipt"));
        if (inspected) n.set("examination", examination(actor)); else n.putNull("examination"); return n;
    }
}
