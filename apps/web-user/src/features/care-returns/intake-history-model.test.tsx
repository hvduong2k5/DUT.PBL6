import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { parseCustomerIntakeHistory, type CustomerIntakeHistory } from "./intake-history-model";
import { CustomerIntakeHistorySnapshot, CustomerIntakeHistoryWorkspace } from "./intake-history";
const order = "11111111-1111-4111-8111-111111111111";
const id = (number: number) => `00000000-0000-4000-8000-${number.toString(16).padStart(12, "0")}`;
const observed = "2026-12-03T00:00:00Z";
const fixture: CustomerIntakeHistory = { contract_version: "care-customer-intakes.v1", order_id: order, observed_at: observed, order_admission_state: "NOT_QUERIED", items: [{ intake_id: id(1), created_at: observed, local_state: "PENDING_LOCAL" }, { intake_id: id(2), created_at: observed, local_state: "CASE_COMMITTED", case_id: id(2) }, { intake_id: id(3), created_at: observed, local_state: "CANCELLED_LOCAL" }], has_more: false };
describe("customer local intake observations", () => {
  it("accepts exact local states, empty results and bound 50-item cursor pages", () => {
    expect(parseCustomerIntakeHistory({ data: fixture }, order)).toEqual(fixture);
    expect(parseCustomerIntakeHistory({ data: { ...fixture, items: [] } }, order).items).toEqual([]);
    const items = Array.from({ length: 50 }, (_, i) => ({ ...fixture.items[0], intake_id: id(i + 2) }));
    expect(parseCustomerIntakeHistory({ data: { ...fixture, items, has_more: true, next_after_intake_id: id(51) } }, order, id(1)).has_more).toBe(true);
  });
  it("rejects private fields, remote assertions and invalid pagination/state bindings", () => {
    for (const data of [
      { ...fixture, customer_id: order }, { ...fixture, order_id: id(9) }, { ...fixture, order_admission_state: "RELEASED" },
      { ...fixture, observed_at: "yesterday" }, { ...fixture, has_more: true }, { ...fixture, next_after_intake_id: id(3) },
      { ...fixture, items: [fixture.items[1], fixture.items[0]] }, { ...fixture, items: [fixture.items[0], fixture.items[0]] },
      { ...fixture, items: [{ ...fixture.items[0], case_id: id(1) }] }, { ...fixture, items: [{ ...fixture.items[1], case_id: id(4) }] },
      { ...fixture, items: [{ ...fixture.items[0], local_state: "REFUNDED" }] }, { ...fixture, items: [{ ...fixture.items[0], key_hash: "private" }] },
      { ...fixture, items: Array.from({ length: 51 }, (_, i) => ({ ...fixture.items[0], intake_id: id(i + 1) })) }
    ]) expect(() => parseCustomerIntakeHistory({ data }, order)).toThrow();
    expect(() => parseCustomerIntakeHistory({ data: fixture }, order, id(1))).toThrow();
    expect(() => parseCustomerIntakeHistory({ data: fixture, private: true }, order)).toThrow();
  });
  it("renders only local observations and committed case links, never retry/create controls", () => {
    const initial = renderToStaticMarkup(<CustomerIntakeHistoryWorkspace />);
    expect(initial).toContain("Mã đơn hàng (UUID)"); expect(initial).toContain("không tạo hồ sơ"); expect(initial).not.toContain('type="file"');
    const html = renderToStaticMarkup(<CustomerIntakeHistorySnapshot history={fixture} />);
    expect(html).toContain("Chưa kiểm tra trạng thái tiếp nhận");
    expect(html).not.toContain("NOT_QUERIED");
    expect(html).toContain(`/orders/${order}`);
    expect(html.replace(/<[^>]*>/g, "")).not.toMatch(/11111111-|00000000-/);
    expect(html).toContain("Không tự gửi lại");
    expect(html).toContain(`/care/returns/${id(2)}`); expect(html).not.toContain(`/care/returns/${id(1)}`); expect(html).not.toContain("<button");
    expect(renderToStaticMarkup(<CustomerIntakeHistorySnapshot history={{ ...fixture, items: [] }} />)).toContain("Hãy kiểm tra trong Hồ sơ của tôi trước khi gửi yêu cầu mới.");
  });
});
