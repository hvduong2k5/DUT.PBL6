import { requestPublicJson } from "@/lib/api-contract";
import type { AddCartItemRequest, OrderCart, UpdateCartItemRequest } from "@/lib/api-contract";
import { cartQuantityLimit } from "@/lib/cart/validation";
import { mapMvpCart } from "@/lib/cart/mvp";
import type { AddCartItemInput, Cart, UpdateCartItemInput } from "@/lib/cart/types";

function pathWithScenario(path: string, mockScenario?: string): string {
  const params = new URLSearchParams();
  if (mockScenario) params.set("mockScenario", mockScenario);
  return `/api/cart${path}${params.size ? `?${params}` : ""}`;
}

async function getCart(mockScenario?: string): Promise<Cart> {
  const response = await requestPublicJson<OrderCart>(pathWithScenario("", mockScenario), { credentials: "include" });
  return mapMvpCart(response.data);
}

async function removeCartItem(itemId: string, revision: number | undefined, mockScenario?: string): Promise<Cart> {
  if (typeof revision !== "number" || !Number.isSafeInteger(revision) || revision < 1) throw new Error("Thiếu phiên bản giỏ hàng. Vui lòng tải lại giỏ trước khi xóa.");
  const response = await requestPublicJson<OrderCart>(pathWithScenario(`/items/${encodeURIComponent(itemId)}`, mockScenario), {
    method: "DELETE",
    credentials: "include",
    ifMatch: `"${revision}"`
  });
  return mapMvpCart(response.data);
}

export class CartQuantityError extends Error {}

export const cartService = {
  get: getCart,

  async addItem(input: AddCartItemInput & { stockAvailable: number | null }, mockScenario?: string): Promise<Cart> {
    const current = await getCart(mockScenario);
    const limit = cartQuantityLimit(input.stockAvailable);
    const existing = current.items.find(item => item.skuId === input.skuId)?.quantity ?? 0;
    if (limit === null) throw new CartQuantityError("Tồn kho đang được đồng bộ. Vui lòng thử lại sau.");
    if (existing + input.quantity > limit) {
      throw new CartQuantityError(`Giỏ đã có ${existing} sản phẩm loại này. Số lượng tối đa hiện tại là ${limit}.`);
    }
    const body: AddCartItemRequest = {
      sku_code: input.skuId,
      quantity: input.quantity,
      revision: current.revision ?? 0
    };
    const response = await requestPublicJson<OrderCart>(pathWithScenario("/items", mockScenario), {
      method: "POST",
      credentials: "include",
      body
    });
    return mapMvpCart(response.data);
  },

  async updateItem(itemId: string, input: UpdateCartItemInput, revision: number, mockScenario?: string): Promise<Cart> {
    const body: UpdateCartItemRequest = { quantity: input.quantity, revision };
    const response = await requestPublicJson<OrderCart>(pathWithScenario(`/items/${encodeURIComponent(itemId)}`, mockScenario), {
      method: "PUT",
      credentials: "include",
      body
    });
    return mapMvpCart(response.data);
  },

  removeItem: removeCartItem,

  async clear(mockScenario?: string): Promise<Cart> {
    let current = await getCart(mockScenario);
    for (const item of current.items) current = await removeCartItem(item.itemId, current.revision, mockScenario);
    return process.env.NODE_ENV === "production" ? current : {
      ...current,
      items: [],
      itemCount: 0,
      subtotalVnd: 0,
      pricingComplete: true,
      hasBlockingIssues: false,
      notices: []
    };
  }
};
