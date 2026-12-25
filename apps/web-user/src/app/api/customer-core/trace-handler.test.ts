import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { publicTraceProxy } from "./trace-handler";

const origin = "http://127.0.0.1:13046";
const record = { qr_code: "CODE-1", product_name: "Fixture" };

beforeEach(() => {
  vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
  vi.stubEnv("WEB_PUBLIC_URL", origin);
  vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
  vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
  vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://gateway.test/api/v1/customer-api");
  vi.stubEnv("TRACEABILITY_UPSTREAM_URL", "");
  vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "");
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

function request() {
  return new NextRequest(`${origin}/api/customer-core/trace/CODE-1`);
}

describe("Public trace BFF", () => {
  it("uses the gateway /api/v2/trace contract by default", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json(record));
    vi.stubGlobal("fetch", fetcher);
    const response = await publicTraceProxy(request(), "CODE-1");
    expect(response.status).toBe(200);
    expect(fetcher).toHaveBeenCalledTimes(1);
    expect(fetcher.mock.calls[0][0]).toBe("https://gateway.test/api/v2/trace/CODE-1");
    expect(await response.json()).toEqual(record);
  });

  it("honours an explicit TRACEABILITY_UPSTREAM_URL prefix", async () => {
    vi.stubEnv("TRACEABILITY_UPSTREAM_URL", "http://127.0.0.1:4010/api/v1/trace");
    const fetcher = vi.fn().mockResolvedValue(Response.json(record));
    vi.stubGlobal("fetch", fetcher);
    await publicTraceProxy(request(), "CODE-1");
    expect(fetcher.mock.calls[0][0]).toBe("http://127.0.0.1:4010/api/v1/trace/CODE-1");
  });

  it("returns a definitive 410 without falling back", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ code: "GONE" }, { status: 410 }));
    vi.stubGlobal("fetch", fetcher);
    const response = await publicTraceProxy(request(), "CODE-1");
    expect(response.status).toBe(410);
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("falls back to the legacy customer-core mount on gateway 404", async () => {
    const fetcher = vi.fn()
      .mockResolvedValueOnce(Response.json({ code: "NOT_FOUND" }, { status: 404 }))
      .mockResolvedValueOnce(Response.json(record));
    vi.stubGlobal("fetch", fetcher);
    const response = await publicTraceProxy(request(), "CODE-1");
    expect(response.status).toBe(200);
    expect(fetcher.mock.calls[1][0]).toBe("https://gateway.test/api/v1/customer-api/trace/CODE-1");
  });

  it("keeps the gateway 404 when the fallback cannot answer", async () => {
    const fetcher = vi.fn()
      .mockResolvedValueOnce(Response.json({ code: "NOT_FOUND" }, { status: 404 }))
      .mockRejectedValueOnce(new Error("down"));
    vi.stubGlobal("fetch", fetcher);
    const response = await publicTraceProxy(request(), "CODE-1");
    expect(response.status).toBe(404);
  });

  it("answers 503 when both routes are unreachable", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("down")));
    const response = await publicTraceProxy(request(), "CODE-1");
    expect(response.status).toBe(503);
  });
});
