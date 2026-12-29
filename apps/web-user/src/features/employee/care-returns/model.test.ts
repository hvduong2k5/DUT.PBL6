import { describe, expect, it } from "vitest";
import { actionPermission, buildAction, needsWaiver, parseAction, prepareAction } from "./model";
import { returnFixture as detail } from "./fixture";
const line = {return_case_line_id: detail.lines[0].case_line_id, approved_quantity: 1, approved_amount_minor: 10000, reason_code: "DAMAGED"};
describe("staff Care Return decisions", () => {
  it("separates a same-SKU exchange from a waiver and a monetary refund", () => {
    const item = { ...detail, requested_resolution: "EXCHANGE_SAME_SKU" };
    const decision = (physical: boolean, amount: number) => buildAction(item, "DECIDE", "Checked", "DAMAGED", physical, [{ ...line, approved_amount_minor: amount }]);
    expect(decision(true, 0).return_required).toBe(true);
    expect(() => decision(true, 10000)).toThrow();
    expect(() => decision(false, 0)).toThrow();
  });

  it("closes only rejected cases with review permission and the original retry payload", () => {
    const body = buildAction({...detail, status: "REJECTED"}, "CLOSE_REJECTED", " Rejection checked ", "", true, []);
    expect(body).toEqual({action: "CLOSE_REJECTED", expected_revision: detail.revision, note: "Rejection checked"});
    expect(actionPermission(body)).toBe("RETURN_CASE_REVIEW");
    expect(needsWaiver(body)).toBe(false);
    expect(prepareAction(body, prepareAction(body)).body).toBe(JSON.stringify(body));
    for (const status of ["REQUESTED", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "IN_FULFILLMENT", "COMPLETED", "CLOSED"]) {
      expect(() => buildAction({...detail, status}, "CLOSE_REJECTED", "Checked", "", false, [])).toThrow();
    }
    expect(parseAction({...body, lines: []})).toBeUndefined();
    expect(parseAction({...body, return_required: false})).toBeUndefined();
  });
  it("binds every decision to revision and immutable case lines", () => {
    expect(buildAction(detail, "DECIDE", " Reviewed ", " DAMAGED ", true, [line])).toMatchObject({expected_revision: 2, note: "Reviewed", reason_code: "DAMAGED", return_required: true, lines: [line]});
    expect(() => buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", true, [])).toThrow();
    expect(() => buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", true, [{...line, return_case_line_id: detail.case_id}])).toThrow();
  });
  it("rejects quantity, money and unsafe-integer overflow", () => {
    for (const bad of [{...line, approved_quantity: 3}, {...line, approved_amount_minor: 10001}, {...line, approved_quantity: 0}, {...line, approved_amount_minor: 0}, {...line, approved_amount_minor: Number.MAX_SAFE_INTEGER + 1}, {...line, approved_quantity: 1.5}]) expect(() => buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", true, [bad])).toThrow();
  });
  it("allows full rejection without a waiver permission or reverse pickup", () => {
    const body = buildAction(detail, "DECIDE", "Not eligible", "NOT_ELIGIBLE", true, [{...line, approved_quantity: 0, approved_amount_minor: 0}]);
    expect(body.return_required).toBe(false); expect(needsWaiver(body)).toBe(false);
    expect(needsWaiver(buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", false, [line]))).toBe(true);
  });
  it("requires a current workflow state, nonblank note and bounded bytes", () => {
    expect(() => buildAction({...detail, status: "NEEDS_INFORMATION"}, "DECIDE", "Reviewed", "DAMAGED", true, [line])).toThrow();
    expect(() => buildAction(detail, "REQUEST_INFORMATION", " ", "", true, [])).toThrow();
    expect(() => buildAction(detail, "REQUEST_INFORMATION", "á".repeat(1001), "", true, [])).toThrow();
    expect(actionPermission(buildAction(detail, "REQUEST_INFORMATION", "More photos", "", true, []))).toBe("RETURN_CASE_REVIEW");
  });
  it("rejects unknown fields, duplicate lines and action normalization tricks", () => {
    const body = buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", true, [line]);
    expect(parseAction({...body, actor_id: "forged"})).toBeUndefined();
    expect(parseAction({...body, action: " DECIDE "})).toBeUndefined();
    expect(parseAction({...body, lines: [line, line]})).toBeUndefined();
    expect(parseAction({...body, lines: [{...line, arbitrary_url: "https://evil.test"}]})).toBeUndefined();
    expect(parseAction({action: "START_REVIEW", expected_revision: 1, note: "Review", return_required: false})).toBeUndefined();
  });
  it("reuses the exact retry key and body, never replacing an uncertain decision", () => {
    const body = buildAction(detail, "DECIDE", "Reviewed", "DAMAGED", true, [line]);
    const pending = prepareAction(body);
    expect(prepareAction(body, pending)).toBe(pending);
    expect(() => prepareAction({...body, expected_revision: 3}, pending)).toThrow();
  });
});
