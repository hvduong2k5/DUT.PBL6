import { beforeEach, describe, expect, it, vi } from "vitest";
import { cartService, CartQuantityError } from "./cart-service";

const request = vi.hoisted(() => vi.fn());
vi.mock("@/lib/api-contract", async importOriginal => ({
  ...await importOriginal<typeof import("@/lib/api-contract")>(),
  requestPublicJson: request
}));

describe("add item using the current cart revision", () => {
  const cart = { data: { revision: 7, items: [{ sku_code: "MX-500", item_id: "a", quantity: 2 }] } };
  beforeEach(() => { request.mockReset().mockResolvedValue(cart); });

  it.each([null, 0, 3])("does not post a second addition when stock is %s", async stockAvailable => {
    await expect(cartService.addItem({ skuId: "MX-500", quantity: 2, stockAvailable })).rejects.toThrow(CartQuantityError);
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("accepts the last unit without posting client stock to Order", async () => {
    await cartService.addItem({ skuId: "MX-500", quantity: 1, stockAvailable: 3 });
    expect(request.mock.calls[1][1].body).toEqual({ sku_code: "MX-500", quantity: 1, revision: 7 });
  });

  it("does not count another SKU against the selected one", async () => {
    await cartService.addItem({ skuId: "MX-250", quantity: 1, stockAvailable: 1 });
    expect(request).toHaveBeenCalledTimes(2);
  });
});
