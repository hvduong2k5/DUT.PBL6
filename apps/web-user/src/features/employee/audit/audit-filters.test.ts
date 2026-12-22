import { describe, expect, it } from "vitest";
import { draftFromFilters, filtersFromSearchParams, offsetFromSearchParams, searchParamsFromDraft } from "./audit-filters";

describe("audit filter URL mapping", () => {
  it("reads only known, non-empty filters and ignores an invalid outcome", () => {
    const params = new URLSearchParams("actor=staff%3A1&outcome=BROKEN&entityType=FULFILLMENT_ORDER&offset=50&unexpected=1");
    expect(filtersFromSearchParams(params)).toEqual({ actor: "staff:1", entityType: "FULFILLMENT_ORDER" });
    expect(offsetFromSearchParams(params)).toBe(50);
    expect(offsetFromSearchParams(new URLSearchParams("offset=-1"))).toBe(0);
  });

  it("drops empty and invalid values when building the URL", () => {
    const params = searchParamsFromDraft({
      from: "2026-12-01T08:30", to: "", actor: " staff:1 ", action: "", outcome: "DENIED",
      entityType: "FULFILLMENT_ORDER", entityId: "", source: "", requestId: ""
    }, 25);
    expect(params.get("from")).toBe(new Date("2026-12-01T08:30").toISOString());
    expect(params.get("actor")).toBe("staff:1");
    expect(params.get("outcome")).toBe("DENIED");
    expect(params.get("entityType")).toBe("FULFILLMENT_ORDER");
    expect(params.get("offset")).toBe("25");
    expect(params.has("to")).toBe(false);
  });

  it("round-trips an applied filter set through the draft inputs", () => {
    const applied = { from: "2026-12-01T01:30:00.000Z", to: "2026-12-02T01:30:00.000Z", outcome: "SUCCESS" as const, requestId: "req-1" };
    const draft = draftFromFilters(applied);
    const params = searchParamsFromDraft(draft);
    expect(params.get("from")).toBe(applied.from);
    expect(params.get("to")).toBe(applied.to);
    expect(params.get("outcome")).toBe("SUCCESS");
    expect(params.get("requestId")).toBe("req-1");
  });
});
