import { describe, expect, it } from "vitest";
import { confirmationStatus, orderVariant } from "./display";

describe("order presentation", () => {
  it("confirms a placed order without repeating its public or internal code", () => {
    const order = { status: "CONFIRMED_COD" as const, statusLabel: "Đã xác nhận COD", orderNumber: "OD123124341", orderId: "internal-id" };
    expect(confirmationStatus(order).title).toBe("Đặt hàng thành công");
  });

  it.each(["PENDING_PAYMENT", "PAYMENT_FINALIZING", "CANCELLED_BY_USER", "CANCELLED_TIMEOUT", "CANCELLED_BY_ADMIN", "DELIVERY_FAILED"] as const)("preserves the status for %s", status => {
    expect(confirmationStatus({ status, statusLabel: "Trạng thái hiện tại" }).title).toBe("Trạng thái hiện tại");
  });

  it("keeps meaningful options and distinguishes otherwise identical items", () => {
    const line = { lineId: "1", skuCode: "MX-500", skuLabel: "Mã SKU: MX-500", productName: "Mè xửng", quantity: 1 };
    expect(orderVariant(line, [line])).toBeUndefined();
    expect(orderVariant({ ...line, skuLabel: "Hộp 500 g" }, [line])).toBe("Hộp 500 g");
    expect(orderVariant(line, [line, { ...line, lineId: "2", skuCode: "MX-250" }])).toBe("MX-500");
  });
});
