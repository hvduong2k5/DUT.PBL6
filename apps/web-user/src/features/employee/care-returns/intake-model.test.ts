import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { parseIntakeCommand, parseIntakeStatus, prepareIntakeCommand } from "./intake-model";
import { IntakeSnapshot } from "./intake";
const id = "11111111-1111-4111-8111-111111111111";
export const intakeFixture = { case_id: id, status: "PENDING" as const, revision: 1, attempts: 0, next_attempt_at: "2026-12-03T00:00:00Z" };
describe("intake cancellation model and status", () => {
  it("validates commands without actor or order overrides", () => {
    expect(parseIntakeCommand({ reason: "Checked" }, false)).toEqual({ reason: "Checked" });
    for (const value of [{}, { reason: " " }, { reason: "x".repeat(2001) }, { reason: "a\0b" }, { reason: "Checked", actor_id: id }, { reason: "Checked", expected_revision: 1 }]) expect(parseIntakeCommand(value, false)).toBeNull();
    for (const expected_revision of [undefined, 0, 1.5, Number.MAX_SAFE_INTEGER, "1"]) expect(parseIntakeCommand({ reason: "Checked", expected_revision }, true)).toBeNull();
    expect(parseIntakeCommand({ reason: "Fixed", expected_revision: 2 }, true)).not.toBeNull();
  });
  it("requires confirmation and immutable identity before creating a retry envelope", () => {
    expect(() => prepareIntakeCommand(id, "Checked", false)).toThrow();
    expect(() => prepareIntakeCommand("bad", "Checked", true)).toThrow();
    expect(() => prepareIntakeCommand(id, "Checked", true, intakeFixture)).toThrow();
    const pending = prepareIntakeCommand(id, " Provider fixed ", true, { ...intakeFixture, status: "REVIEW_REQUIRED", revision: 4 });
    expect(JSON.parse(pending.body)).toEqual({ reason: "Provider fixed", expected_revision: 4 }); expect(pending.retry).toBe(true); expect(pending.key.length).toBeGreaterThanOrEqual(16);
    expect(JSON.stringify(pending)).not.toContain("order_id");
  });
  it("rejects private, mismatched or fabricated status projections", () => {
    expect(parseIntakeStatus({ data: intakeFixture }, id)).toEqual(intakeFixture);
    for (const data of [{ ...intakeFixture, status: "REVIEW_REQUIRED", failure_code: "RETRY_EXHAUSTED" }, { ...intakeFixture, status: "CONFIRMED", confirmed_at: "2026-12-03T01:00:00Z" }]) expect(parseIntakeStatus({ data }, id)).toEqual(data);
    for (const value of [{ data: { ...intakeFixture, reason: "private" } }, { data: intakeFixture, token: "private" }, { data: { ...intakeFixture, case_id: "bad" } }, { data: { ...intakeFixture, status: "CONFIRMED" } }, { data: { ...intakeFixture, attempts: 9 } }, { data: { ...intakeFixture, confirmed_at: null } }]) expect(() => parseIntakeStatus(value, id)).toThrow();
  });
  it("does not present pending as remote release or money movement", () => {
    const html = renderToStaticMarkup(React.createElement(IntakeSnapshot, { value: intakeFixture }));
    expect(html).toContain("chưa được coi là đã gỡ chặn"); expect(html).toContain("không hoàn tiền"); expect(html).not.toContain("Đơn hàng đã xác nhận");
    const confirmed = renderToStaticMarkup(React.createElement(IntakeSnapshot, { value: { ...intakeFixture, status: "CONFIRMED", confirmed_at: "2026-12-03T01:00:00Z" } }));
    expect(confirmed).toContain("Đơn hàng đã xác nhận");
  });
});
