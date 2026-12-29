import { orderIdPattern } from "@/features/care-returns/options-model";

export function orderHint(value?: string | string[]) {
  return typeof value === "string" && orderIdPattern.test(value) ? value : "";
}

export function ticketUrl(orderId: string, refund = false) {
  const id = orderHint(orderId);
  return id ? `/support/request?orderId=${id}${refund ? "&topic=RETURN_REFUND" : ""}` : "/support/request";
}

export type AfterSalesMode = "intake" | "advice" | "legacy";

export function afterSalesLink(orderId: string, mode: AfterSalesMode) {
  if (mode === "advice") {
    return { href: ticketUrl(orderId, true), label: "Hỏi về đổi trả hoặc hoàn tiền" };
  }
  if (mode === "intake") {
    const id = orderHint(orderId);
    return { href: id ? `/care/returns/create?orderId=${id}` : "/care/returns/create", label: "Tạo yêu cầu trả hàng" };
  }
  return { href: `/orders/${encodeURIComponent(orderId)}/after-sales/request`, label: "Tạo yêu cầu hậu mãi / đổi trả" };
}
