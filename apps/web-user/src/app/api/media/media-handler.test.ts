import { afterEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { handleMediaRequest, isMediaPurpose, mediaStorageUploadTarget } from "./media-handler";

const base = "http://127.0.0.1:3000";

function setupOidc() {
  vi.stubEnv("WEB_AUTH_MODE", "oidc");
  vi.stubEnv("WEB_PUBLIC_URL", base);
  vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
  vi.stubEnv("WEB_OIDC_ISSUER", "https://issuer.example.test");
  vi.stubEnv("WEB_OIDC_CLIENT_ID", "frontend-web");
  vi.stubEnv("WEB_OIDC_COOKIE_SECRET", "test-secret-for-media-handler-32ch");
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

describe("media BFF relay", () => {
  it("accepts only known media purposes", () => {
    expect(isMediaPurpose("REFUND_EVIDENCE")).toBe(true);
    expect(isMediaPurpose("CATALOG_PRODUCT")).toBe(true);
    expect(isMediaPurpose("SUPPORT_ATTACHMENT")).toBe(false);
    expect(isMediaPurpose(undefined)).toBe(false);
  });

  it("only allows presigned URLs on the configured storage origin", () => {
    vi.stubEnv("MEDIA_STORAGE_UPLOAD_ORIGIN", "https://s3.example.test");
    expect(mediaStorageUploadTarget("https://s3.example.test/om-documents/a.jpg?sig=1").url.hostname).toBe("s3.example.test");
    expect(() => mediaStorageUploadTarget("https://evil.example.test/a.jpg?sig=1")).toThrow("Untrusted upload origin");
    expect(() => mediaStorageUploadTarget("https://user:pw@s3.example.test/a.jpg")).toThrow("Untrusted upload origin");
  });

  it("returns 404 for unknown routes without calling upstream", async () => {
    setupOidc();
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    const response = await handleMediaRequest(new NextRequest(`${base}/api/media/nope`), ["nope"]);
    expect(response.status).toBe(404);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("rejects uploads without a trusted access token (401)", async () => {
    setupOidc();
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    const response = await handleMediaRequest(
      new NextRequest(`${base}/api/media/uploads`, {
        method: "POST",
        headers: { Origin: base, "Content-Type": "image/jpeg" },
        body: new Uint8Array([1, 2, 3]) as BodyInit,
      }),
      ["uploads"],
    );
    expect(response.status).toBe(401);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("returns 503 in Identity-BFF mode instead of forwarding an opaque session", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("WEB_PUBLIC_URL", base);
    vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    const response = await handleMediaRequest(
      new NextRequest(`${base}/api/media/uploads`, {
        method: "POST",
        headers: {
          Origin: base,
          "Content-Type": "image/jpeg",
          Cookie: "OMAMA_SESSION=00000000-0000-4000-8000-000000000001",
        },
        body: new Uint8Array([1, 2, 3]) as BodyInit,
      }),
      ["uploads"],
    );
    expect(response.status).toBe(503);
    const body = (await response.json()) as { code?: string };
    expect(body.code).toBe("MEDIA_AUTH_UNAVAILABLE");
    expect(fetcher).not.toHaveBeenCalled();
  });
});
