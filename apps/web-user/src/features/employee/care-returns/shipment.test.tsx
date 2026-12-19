import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import { ReturnShipment, ShipmentSnapshot } from "./shipment";
const id = "11111111-1111-4111-8111-111111111111";
describe("staff reverse shipment panel", () => {
  it("keeps an unlinked case empty without fetching or offering creation", () => {
    const fetchMock = vi.spyOn(globalThis, "fetch");
    try {
      const html = renderToStaticMarkup(<ReturnShipment caseId={id} shipmentId="" />);
      expect(html).toContain("Chưa có mã chuyến"); expect(html).not.toContain("<button");
      expect(fetchMock).not.toHaveBeenCalled();
    } finally { fetchMock.mockRestore(); }
  });
  it("requires an explicit read and does not show a fabricated success", () => {
    const html = renderToStaticMarkup(<ReturnShipment caseId={id} shipmentId={id} />);
    expect(html).toContain("Tải trạng thái chuyến hoàn"); expect(html).not.toContain("Đã tạo chuyến");
    expect(html).toContain("không xác nhận đã lấy hàng"); expect(html).toContain("hoàn tiền");
  });
  it("labels only creation states and provider revision", () => {
    const html = renderToStaticMarkup(<ShipmentSnapshot value={{ return_shipment_id: id, status: "CREATION_FAILED", revision: 3 }} />);
    expect(html).toContain("Tạo chuyến thất bại"); expect(html).toContain("Phiên bản Shipping");
    expect(html).not.toContain("<a"); expect(html).not.toContain("<button");
  });
});
