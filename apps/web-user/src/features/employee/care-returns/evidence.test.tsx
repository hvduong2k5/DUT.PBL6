import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { parseEvidenceAccess, ReturnEvidence } from "./evidence";
const fileId = "11111111-1111-4111-8111-111111111111";
const now = Date.parse("2026-11-30T00:00:00Z");
const result = (url = "https://storage.test/object?signature=short-lived", expires = "2026-11-30T00:01:00Z") => ({data: {file_id: fileId, access_url: url, access_url_expires_at: expires}});
describe("staff Return evidence viewer", () => {
  afterEach(() => vi.unstubAllEnvs());
  it("accepts an unexpired verified file response", () => { expect(parseEvidenceAccess(result(), fileId, now).url).toContain("https://storage.test/"); });
  it("rejects expired, mismatched and unsafe links", () => {
    for (const url of ["javascript:alert(1)", "data:text/html,test", "https://user:password@storage.test/object", "https://storage.test/object#fragment", "http://untrusted.test/object"]) expect(() => parseEvidenceAccess(result(url), fileId, now)).toThrow();
    expect(() => parseEvidenceAccess(result(undefined, "2026-11-29T00:00:00Z"), fileId, now)).toThrow();
    expect(() => parseEvidenceAccess(result(), "other-file", now)).toThrow();
  });
  it("only allows local HTTP outside production", () => {
    vi.stubEnv("NODE_ENV", "development"); expect(parseEvidenceAccess(result("http://localhost:9010/object"), fileId, now).url).toContain("localhost");
    vi.stubEnv("NODE_ENV", "production"); expect(() => parseEvidenceAccess(result("http://localhost:9010/object"), fileId, now)).toThrow();
  });
  it("does not embed private URLs or auto-fetch files during initial rendering", () => {
    const html = renderToStaticMarkup(<ReturnEvidence caseId={fileId} fileIds={[fileId, fileId]} />);
    expect(html).toContain("Cấp liên kết xem"); expect(html).not.toContain("<a "); expect(html).not.toContain("signature"); expect(html.match(/<li>/gu)).toHaveLength(1);
  });
});
