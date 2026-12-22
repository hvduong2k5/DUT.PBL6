import type { OrderDetail, OrderLine } from "./types";

export function confirmationStatus(order: Pick<OrderDetail, "status" | "statusLabel">) {
  if (order.status.startsWith("CANCELLED_") || order.status === "DELIVERY_FAILED") {
    return { title: order.statusLabel, symbol: "!" };
  }
  if (order.status === "PENDING_PAYMENT" || order.status === "PAYMENT_FINALIZING") {
    return { title: order.statusLabel, symbol: "◷" };
  }
  return { title: "Đặt hàng thành công", symbol: "✓" };
}

// Some snapshots only carry a SKU code. Keep it if it distinguishes variants.
export function orderVariant(line: OrderLine, lines: OrderLine[]) {
  if (line.skuLabel !== line.skuCode && line.skuLabel !== `Mã SKU: ${line.skuCode}`) return line.skuLabel;
  return lines.some(other => other.productName === line.productName && other.skuCode !== line.skuCode)
    ? line.skuCode
    : undefined;
}
