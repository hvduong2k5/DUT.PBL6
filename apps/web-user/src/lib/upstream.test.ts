import { afterEach, describe, expect, it, vi } from "vitest";
import { aiAgentUpstreamUrl, customerCommerceUpstreamUrl, gatewayUpstreamUrl, traceabilityPublicUpstreamUrl } from "./upstream";

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("gatewayUpstreamUrl", () => {
  it("prefers an explicit API_GATEWAY_UPSTREAM_URL over every other source", () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1/");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://identity.test/api/v1");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://gateway.test/api/v1/customer-api");
    expect(gatewayUpstreamUrl()).toBe("https://gateway.test/api/v1");
  });

  it("uses IDENTITY_UPSTREAM_URL in identity-bff mode, as the catalog and registration routes always have", () => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://gateway.test/api/v1/customer-api");
    expect(gatewayUpstreamUrl()).toBe("https://gateway.test/api/v1");
  });

  it("derives the gateway root from the customer-api mount in oidc mode (the deployed F-12 shape)", () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://api.example.test/api/v1/customer-api");
    expect(gatewayUpstreamUrl()).toBe("https://api.example.test/api/v1");
  });

  it("passes a root-shaped CUSTOMER_CORE_UPSTREAM_URL through unchanged (local mock)", () => {
    vi.stubEnv("WEB_AUTH_MODE", "legacy");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "http://127.0.0.1:4010/api/v1");
    expect(gatewayUpstreamUrl()).toBe("http://127.0.0.1:4010/api/v1");
  });

  it("falls back to the local mock default when nothing is configured", () => {
    vi.stubEnv("WEB_AUTH_MODE", "legacy");
    expect(gatewayUpstreamUrl()).toBe("http://127.0.0.1:4010/api/v1");
  });
});

describe("customerCommerceUpstreamUrl", () => {
  it("stays on the identity BFF mount in identity-bff mode, where the session id is translated", () => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://gateway.test/api/v1/customer-api");
    expect(customerCommerceUpstreamUrl()).toBe("https://gateway.test/api/v1/customer-api");
  });

  it("uses the gateway root in oidc mode, where services verify the JWT themselves (the deployed shape)", () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("CUSTOMER_CORE_UPSTREAM_URL", "https://api.example.test/api/v1/customer-api");
    expect(customerCommerceUpstreamUrl()).toBe("https://api.example.test/api/v1");
  });
});

describe("aiAgentUpstreamUrl", () => {
  it("prefers AI_AGENT_UPSTREAM_URL, else derives the gateway origin", () => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.stubEnv("AI_AGENT_UPSTREAM_URL", "");
    expect(aiAgentUpstreamUrl()).toBe("https://gateway.test");
    vi.stubEnv("AI_AGENT_UPSTREAM_URL", "http://ai.test:8018/");
    expect(aiAgentUpstreamUrl()).toBe("http://ai.test:8018");
  });
});

describe("traceabilityPublicUpstreamUrl", () => {
  it("defaults to the gateway /api/v2/trace prefix, explicit override wins", () => {
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.stubEnv("TRACEABILITY_UPSTREAM_URL", "");
    expect(traceabilityPublicUpstreamUrl()).toBe("https://gateway.test/api/v2/trace");
    vi.stubEnv("TRACEABILITY_UPSTREAM_URL", "http://127.0.0.1:4010/api/v1/trace/");
    expect(traceabilityPublicUpstreamUrl()).toBe("http://127.0.0.1:4010/api/v1/trace");
  });
});

describe("analyticsAdminUpstreamUrl", () => {
  it("routes through the gateway root when a gateway upstream is configured", async () => {
    const { analyticsAdminUpstreamUrl } = await import("./upstream");
    vi.stubEnv("ANALYTICS_ADMIN_UPSTREAM_URL", "");
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "https://gateway.test/api/v1");
    expect(analyticsAdminUpstreamUrl()).toBe("https://gateway.test/api/v1/admin/analytics");
  });

  it("keeps the explicit full-prefix pilot override and stays disabled without any upstream", async () => {
    const { analyticsAdminUpstreamUrl } = await import("./upstream");
    vi.stubEnv("ANALYTICS_ADMIN_UPSTREAM_URL", "http://127.0.0.1:18011/api/v1/admin/analytics/");
    expect(analyticsAdminUpstreamUrl()).toBe("http://127.0.0.1:18011/api/v1/admin/analytics");
    vi.stubEnv("ANALYTICS_ADMIN_UPSTREAM_URL", "");
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "");
    vi.stubEnv("IDENTITY_UPSTREAM_URL", "");
    expect(analyticsAdminUpstreamUrl()).toBeUndefined();
  });
});
