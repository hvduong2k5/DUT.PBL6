import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CustomerReturnWorkspace } from "./workspace";

describe("Care Return workspace initial rendering", () => {
  it("shows loading and scope without legacy creation or banking controls", () => {
    const html = renderToStaticMarkup(<CustomerReturnWorkspace />);
    expect(html).toContain("Đang tải hồ sơ");
    expect(html).toContain("/care/returns");
    expect(html).toContain("tiến độ hoàn tiền");
    expect(html).not.toContain("Tạo hồ sơ mới chưa mở");
    expect(html).not.toContain("refundAccountNumber");
    expect(html).not.toContain("<form");
  });
});
