import { describe, expect, it } from "vitest";
import { closedPeriod, orderMetrics } from "./order-period";

describe("closed Vietnam order reporting", () => {
  it("uses completed days and an exclusive upper bound across the new year", () => {
    const t = new Date("2026-12-31T17:01:00Z");
    expect(closedPeriod({}, t)).toMatchObject({ from: "2026-12-25", through: "2026-12-31", to: "2027-01-01" });
    expect(closedPeriod({ through: "2026-11-15", period: "7" }, t)).toMatchObject({ from: "2026-11-09", to: "2026-11-16" });
  });
  it.each(["2026-02-31", "2026-12-24", "2028-02-29", "bad"])("ignores invalid or unclosed dates %s", through => {
    expect(closedPeriod({ through, period: "1" }, new Date("2026-12-24T10:00:00Z")).from).toBe("2026-12-23");
  });
  it("distinguishes a certified zero from missing counts and retains incomplete states", () => {
    const arg = { from: "a", to: "b", metrics: [
      { metricId: "orders_paid", quality: "FRESH", value: "0" },
      { metricId: "orders_completed", quality: "UNAVAILABLE", value: null }
    ] };
    expect(orderMetrics(arg,"a","b").map(m => m.value)).toEqual(["0",null]);
    arg.metrics[0].quality = "PARTIAL";
    expect(orderMetrics(arg,"a","b")[0].note).toContain("Thiếu ngày");
    arg.metrics[0].quality = "STALE";
    expect(orderMetrics(arg,"a","b")[0].note).toContain("trễ");
    expect(() => orderMetrics(arg,"x","y")).toThrow();
    arg.metrics[0].value = null;
    expect(() => orderMetrics(arg,"a","b")).toThrow();
  });
});
