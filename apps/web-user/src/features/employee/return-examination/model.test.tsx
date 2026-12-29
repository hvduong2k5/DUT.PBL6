import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { bindExamination, parseExaminationContext, prepareExaminationCommand, validExaminationCommand } from "./model";
import { ExaminationSnapshot } from "./workbench";
import { context, examination, lineID, ownerID, requestID, counts } from "./fixture.test-data";

describe("warehouse examination model and immutable display", () => {
  it("requires retained custody and exact closed count partition including explicit zero shortages", () => {
    expect(parseExaminationContext({ data: context }, requestID)).toEqual(context);
    const command = prepareExaminationCommand(context, counts, " Observed ");
    expect(command).toMatchObject({ reason: "Observed", goods_receipt_id: context.goods_receipt.receipt_id, lines: examination.lines });
    for (const raw of ["", "-1", "1.1", "01", "2", "0", "2147483648"]) expect(() => prepareExaminationCommand(context, { [lineID]: { intact: raw, damaged: "0", undetermined: "0" } }, "Observed")).toThrow();
    expect(() => prepareExaminationCommand(context, counts, "é".repeat(501))).toThrow();
    expect(() => prepareExaminationCommand(context, counts, "\0")).toThrow();
    const c = structuredClone(context); c.approved_lines.push({ case_line_id: ownerID, order_line_id: "line-2", sku: "OCOP-2", approved_quantity: 1 }); c.goods_receipt.lines.push({ case_line_id: ownerID, received_quantity: 0 });
    expect(prepareExaminationCommand(c, { ...counts, [ownerID]: { intact: "0", damaged: "0", undetermined: "0" } }, "Shortage observed").lines).toHaveLength(2);
    expect(() => prepareExaminationCommand(c, counts, "Missing zero")).toThrow();
    for (const bad of [{ ...command, actor: ownerID }, { ...command, lines: [...command.lines, ...command.lines] }, { ...command, lines: [{ ...command.lines[0], intact_quantity: 2147483647, damaged_quantity: 1 }] }]) expect(validExaminationCommand(bad)).toBe(false);
  });
  it("rejects foreign scope, custody, actor, altered partition, private fields and fake release status", () => {
    for (const bad of [{ ...context, private: "secret" }, { ...context, goods_receipt: null }, { ...context, examination: { ...examination, goods_receipt_id: requestID } }, { ...context, examination: { ...examination, scope_hash: "b".repeat(64) } }, { ...context, examination: { ...examination, lines: [{ ...examination.lines[0], intact_quantity: 2 }] } }, { ...context, examination: { ...examination, disposition: "RESTOCKABLE" } }, { ...context, examination: { ...examination, reason: "private" } }]) expect(() => parseExaminationContext({ data: bad }, requestID)).toThrow();
    expect(() => bindExamination({ ...examination, inspected_by: requestID }, context, prepareExaminationCommand(context, counts, "Observed"), ownerID)).toThrow();
    expect(() => prepareExaminationCommand({ ...context, examination }, counts, "Cannot edit")).toThrow();
    const html = renderToStaticMarkup(<ExaminationSnapshot context={context} examination={examination} />);
    expect(html).toContain("hàng đang cách ly, chờ quyết định xử lý"); expect(html).not.toContain("QUARANTINE"); expect(html).not.toContain("RECORDED_PENDING_DISPOSITION"); expect(html).toContain("không xác nhận an toàn thực phẩm"); expect(html).not.toContain("Hoàn tiền thành công");
  });
});
