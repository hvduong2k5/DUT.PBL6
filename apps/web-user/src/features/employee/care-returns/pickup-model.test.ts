import { describe, expect, it } from "vitest";
import { parsePickupJson, parsePickupStatus, preparePickupCommand, validPickupCommand, type PickupStatus } from "./pickup-model";
const id = "11111111-1111-4111-8111-111111111111";
const decision = "22222222-2222-4222-8222-222222222222";
export const pickupFixture: PickupStatus = { case_id: id, decision_id: decision, status: "REVIEW_REQUIRED", revision: 4, attempts: 8, next_attempt_at: "2026-12-03T00:00:00Z", failure_code: "RETRY_EXHAUSTED" };
describe("pickup recovery contract", () => {
  it("requires exact case/decision and excludes private or inconsistent projection", () => {
    expect(parsePickupStatus({ data: pickupFixture }, id, decision)).toEqual(pickupFixture);
    for (const data of [{ ...pickupFixture, lease_id: id }, { ...pickupFixture, case_id: decision }, { ...pickupFixture, decision_id: "wrong" }, { ...pickupFixture, revision: 0 }, { ...pickupFixture, attempts: 9 }, { ...pickupFixture, failure_code: "ORDER_CONFLICT" }, { ...pickupFixture, confirmed_at: pickupFixture.next_attempt_at }, { ...pickupFixture, status: "CONFIRMED" }, { ...pickupFixture, next_attempt_at: "invalid" }]) expect(() => parsePickupStatus({ data }, id)).toThrow();
    expect(() => parsePickupStatus({ data: pickupFixture }, id, id)).toThrow();
    expect(() => parsePickupStatus({ data: pickupFixture, reason: "private" }, id)).toThrow();
  });
  it("prepares a frozen reasoned command only from a reviewed failure", () => {
    const command = preparePickupCommand(id, " Provider checked ", true, pickupFixture);
    expect(command).toEqual({ id, decision, key: expect.any(String), body: '{"reason":"Provider checked","expected_revision":4}' });
    expect(command.key).toMatch(/^[0-9a-f-]{36}$/u);
    expect(() => preparePickupCommand(id, "Checked", false, pickupFixture)).toThrow();
    for (const status of ["PENDING", "CONFIRMED"] as const) expect(() => preparePickupCommand(id, "Checked", true, { ...pickupFixture, status })).toThrow();
    expect(() => preparePickupCommand(decision, "Checked", true, pickupFixture)).toThrow();
    for (const reason of [" ", "x".repeat(2001), "bad\0reason"]) expect(() => preparePickupCommand(id, reason, true, pickupFixture)).toThrow();
    expect(validPickupCommand({ reason: "a", expected_revision: 2147483647 })).toBe(false);
  });
  it("rejects duplicate and escaped duplicate JSON names without changing string values", () => {
    for (const text of ['{"reason":"a","reason":"b"}', '{"reason":"a","rea\\u0073on":"b"}', '{"data":{"revision":1,"revision":2}}', '{}{}']) expect(() => parsePickupJson(text)).toThrow();
    for (const value of [{ reason: 'Contains "reason": and { brackets } with \\ escapes', expected_revision: 4 }, { data: [{ key: 1 }, { key: 2 }] }]) expect(parsePickupJson(JSON.stringify(value))).toEqual(value);
  });
});
