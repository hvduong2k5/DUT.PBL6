import { describe, expect, it } from "vitest";
import { parseShipmentStatus } from "./shipment-model";
const id = "11111111-1111-4111-8111-111111111111";
const valid = { data: { return_shipment_id: id, status: "CREATED", revision: 1 } };
describe("Care reverse shipment projection", () => {
  it("accepts the three creation states and only an unlinked null", () => {
    for (const status of ["CREATING", "CREATED", "CREATION_FAILED"]) expect(parseShipmentStatus({ data: { ...valid.data, status } }, id)?.status).toBe(status);
    expect(parseShipmentStatus({ data: null })).toBeNull();
    expect(() => parseShipmentStatus({ data: null }, id)).toThrow();
    expect(() => parseShipmentStatus(valid, "22222222-2222-4222-8222-222222222222")).toThrow();
  });
  it("rejects private fields, unsupported states, malformed IDs and unsafe revisions", () => {
    for (const value of [null, [], {}, { data: false }, { ...valid, private: "address" }, { data: { ...valid.data, phone: "private" } },
      ...["DELIVERED", "__proto__", "toString"].map(status => ({ data: { ...valid.data, status } })),
      ...[0, -1, 1.5, null, "1", Number.MAX_SAFE_INTEGER + 1].map(revision => ({ data: { ...valid.data, revision } })),
      ...["../other", "00000000-0000-0000-0000-000000000000", "not-a-uuid"].map(return_shipment_id => ({ data: { ...valid.data, return_shipment_id } })),
      { data: { return_shipment_id: id, revision: 1 } },
    ]) expect(() => parseShipmentStatus(value)).toThrow();
  });
});
