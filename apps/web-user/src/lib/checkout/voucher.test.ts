import { describe, expect, it, vi } from "vitest";
import type { OrderQuote } from "@/lib/api-contract";
import { checkoutCampaignToken, rememberCheckoutCampaign } from "./campaign";
import { restorePendingCheckout, savePendingCheckout } from "./pending-checkout";
import { buildMvpAcceptRequest, mapMvpCheckoutQuote, buildMvpQuoteRequest } from "./mvp";

const quote = {
  quote_id: "quote-1", cart_revision: 1, payment_method: "VIETQR", subtotal: 100000,
  shipping_fee: 20000, merchandise_discount: 10000, shipping_discount: 0, final_amount: 110000,
  voucher_code: "WELCOME", expires_at: "2026-11-14T10:00:00Z", shipping_expires_at: "2026-11-14T10:01:00Z",
  items: [{ sku_code: "SKU", quantity: 1, product_name: "Product", unit_price: 100000 }]
} as OrderQuote;

describe("server-owned checkout discounts", () => {
  it("displays the voucher and its authoritative discount", () => {
    expect(mapMvpCheckoutQuote(quote)).toMatchObject({ voucherCode: "WELCOME", merchandiseDiscountVnd: 10000, shippingDiscountVnd: 0, totalVnd: 110000 });
  });
  it("rejects incoherent or excessive discounts", () => {
    expect(() => mapMvpCheckoutQuote({ ...quote, final_amount: 120000 })).toThrow();
    expect(() => mapMvpCheckoutQuote({ ...quote, shipping_discount: 30000 })).toThrow();
  });
  it("keeps undiscounted existing quotes compatible", () => {
    expect(mapMvpCheckoutQuote({ ...quote, merchandise_discount: undefined, shipping_discount: undefined, final_amount: 120000 }).totalVnd).toBe(120000);
  });
  it("submits only the voucher code with the quote input", () => {
    const input = { cartRevision: 1, paymentMethod: "VIETQR", selectedAddressId: "address", recipient: { fullName: "Test", phone: "0900000000", email: "" }, address: { provinceCode: "75", provinceName: "Hue", wardCode: "01", wardName: "Ward", addressLine: "Street" }, voucherCode: "WELCOME" } as const;
    expect(buildMvpQuoteRequest({ ...input, voucherCode: "" })).not.toHaveProperty("voucher_code");
    expect(buildMvpQuoteRequest(input)).toEqual({ cart_revision: 1, payment_method: "VIETQR", shipping_address_id: "address", voucher_code: "WELCOME" });
  });
});

describe("checkout attribution across reloads", () => {
  const current = mapMvpCheckoutQuote({ ...quote, quote_id: "89a76374-9814-4238-820a-5df9eeab53ca" });

  it("replays the original campaign and idempotency key even after the active campaign changes", () => {
    const storage = new Map<string, string>();
    const token = current.quoteId + ".4102444800." + "a".repeat(64);
    const location = { search: "?campaign=" + token };
    vi.stubGlobal("window", { location, sessionStorage: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => storage.set(key, value)
    } });
    try {
      rememberCheckoutCampaign();
      const attempt = { scope: "customer", key: "checkout-replay-1234", request: buildMvpAcceptRequest(current, checkoutCampaignToken()) };
      expect(savePendingCheckout(attempt)).toBe(true);
      location.search = "?campaign=" + token.replace(/a$/, "b");
      rememberCheckoutCampaign();
      expect(checkoutCampaignToken()).toBe(token.replace(/a$/, "b"));
      expect(restorePendingCheckout("guest")).toBeNull();
      const restored = restorePendingCheckout(attempt.scope);
      expect(restored).toEqual(attempt);
      expect(restored?.request.campaign_token).toBe(token);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("leaves ordinary checkout requests unchanged", () => {
    expect(buildMvpAcceptRequest(current)).toStrictEqual({
      quote_id: current.quoteId, cart_revision: 1, payment_method: "VIETQR"
    });
  });
});
