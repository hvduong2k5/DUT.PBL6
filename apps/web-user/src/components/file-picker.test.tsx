import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { FilePicker } from "./file-picker";

describe("FilePicker", () => {
  it("renders a styled choose button, empty label and hidden native input", () => {
    const html = renderToStaticMarkup(<FilePicker accept="image/png" multiple ariaLabel="Ảnh bằng chứng" onChange={() => undefined} />);
    expect(html).toContain("Chọn tệp");
    expect(html).toContain("Chưa chọn tệp nào");
    expect(html).toContain('type="file"');
    expect(html).toContain('accept="image/png"');
    expect(html).toContain('aria-label="Ảnh bằng chứng"');
    expect(html).toContain("file-picker-input");
  });
  it("shows the parent-controlled selected label and disabled state", () => {
    const html = renderToStaticMarkup(<FilePicker disabled selectedLabel="logo.png" buttonLabel="Chọn ảnh" onChange={() => undefined} />);
    expect(html).toContain("Chọn ảnh");
    expect(html).toContain("logo.png");
    expect(html).toContain("is-disabled");
    expect(html).toContain("disabled");
  });
});
