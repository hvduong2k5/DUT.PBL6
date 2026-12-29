import { afterEach, describe, expect, it, vi } from "vitest";
import { afterSalesLink, orderHint, ticketUrl } from "./order-help";
import { careReturnCreateEnabled } from "./care-rollout";

const id = "11111111-1111-4111-8111-111111111111";

describe("order help and return intake", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("keeps one order across support and sign-in without accepting arbitrary query values", () => {
    expect(ticketUrl(id)).toBe(`/support/request?orderId=${id}`);
    for (const value of [undefined, [id, id], "00000000-0000-0000-0000-000000000000", "ORD-01", id + "&topic=PAYMENT"]) {
      expect(orderHint(value)).toBe("");
      expect(ticketUrl(orderHint(value), true)).toBe("/support/request");
    }
  });

  it("distinguishes a support question from a native return or legacy after-sales request", () => {
    expect(afterSalesLink(id, "advice")).toEqual({
      href: `/support/request?orderId=${id}&topic=RETURN_REFUND`, label: "Hỏi về đổi trả hoặc hoàn tiền",
    });
    expect(afterSalesLink(id, "intake").href).toBe(`/care/returns/create?orderId=${id}`);
    expect(afterSalesLink(id, "legacy").href).toBe(`/orders/${id}/after-sales/request`);
  });

  it("requires every intake switch before offering the form", () => {
    const flags = ["CARE_RETURNS_ENABLED", "CARE_RETURN_OPTIONS_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED",
      "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_CREATE_FORM_ENABLED"];
    for (const flag of flags) vi.stubEnv(flag, "true");
    expect(careReturnCreateEnabled()).toBe(true);
    for (const flag of flags) {
      vi.stubEnv(flag, "false");
      expect(careReturnCreateEnabled()).toBe(false);
      vi.stubEnv(flag, "true");
    }
  });
});
