import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CustomerReturnOptions, ReturnOptionsSnapshot } from "./options";
import { optionsError, parseOptionsJson, parseReturnOptions } from "./options-model";

export const optionsOrderId = "11111111-1111-4111-8111-111111111111";
export const optionsFixture = { data: {
  contract_version: "care-return-options.v1" as const, order_id: optionsOrderId,
  captured_at: "2026-12-03T00:00:00Z", eligibility_expires_at: "2026-12-04T00:00:00Z",
  resolution: "RETURN_AND_REFUND" as const, max_requested_lines: 50 as const, max_evidence_files: 6 as const,
  lines: [{ order_line_id: "line-1", sku: "OCOP-01", product_name: "Mè xửng", purchased_quantity: 3, order_reported_available_quantity: 2 }]
} };
describe("customer Return preparation projection", () => {
  it("accepts exact bound projection and empty lines", () => {
    expect(parseReturnOptions(optionsFixture, optionsOrderId)).toEqual(optionsFixture.data);
    expect(parseReturnOptions({ data: { ...optionsFixture.data, lines: [] } }, optionsOrderId).lines).toEqual([]);
  });
  it("rejects private fields, identity mismatch, invalid timestamps and unsafe quantities", () => {
    for (const data of [
      { ...optionsFixture.data, customer_id: "private" }, { ...optionsFixture.data, order_id: "foreign" },
      { ...optionsFixture.data, captured_at: "yesterday" }, { ...optionsFixture.data, eligibility_expires_at: optionsFixture.data.captured_at },
      { ...optionsFixture.data, max_evidence_files: 7 }, { ...optionsFixture.data, lines: [...optionsFixture.data.lines, ...optionsFixture.data.lines] },
      ...[0, 4, 1.5, "2", Number.MAX_SAFE_INTEGER + 1].map(order_reported_available_quantity => ({ ...optionsFixture.data, lines: [{ ...optionsFixture.data.lines[0], order_reported_available_quantity }] })),
      { ...optionsFixture.data, lines: [{ ...optionsFixture.data.lines[0], address: "private" }] }
    ]) expect(() => parseReturnOptions({ data }, optionsOrderId)).toThrow();
    expect(() => parseReturnOptions({ ...optionsFixture, private: true }, optionsOrderId)).toThrow();
  });
  it("rejects ambiguous duplicate keys and trailing JSON", () => {
    for (const input of ['{"data":{},"d\\u0061ta":{}}', '{"data":{"lines":[{"sku":"a","sku":"b"}]}}', '{} {}']) expect(() => parseOptionsJson(input)).toThrow();
    expect(parseOptionsJson(JSON.stringify({ text: '{"sku":"a"}', nested: [{ sku: "a" }, { sku: "b" }] }))).toBeTruthy();
  });
  it("renders preparation without create, financial or evidence controls", () => {
    const html = renderToStaticMarkup(<CustomerReturnOptions />);
    expect(html).toContain("Mã đơn hàng (UUID)"); expect(html).toContain("Tạo hồ sơ mới chưa mở");
    expect(html).not.toContain('type="file"'); expect(html).not.toContain("Idempotency");
    const snapshot = renderToStaticMarkup(<ReturnOptionsSnapshot options={optionsFixture.data} />);
    expect(snapshot).toContain("Mè xửng"); expect(snapshot).toContain("không phải giữ chỗ");
    expect(snapshot).not.toContain("<button");
    expect(renderToStaticMarkup(<ReturnOptionsSnapshot options={{ ...optionsFixture.data, lines: [] }} />)).toContain("không báo sản phẩm");
    for (const status of [401, 403, 404, 409, 429, 503]) expect(optionsError(status)).not.toContain("undefined");
  });
});
