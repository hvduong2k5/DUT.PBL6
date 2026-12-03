import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import LoginPage from "./page";

vi.mock("@/components/layout/auth-page", () => ({
  AuthPage: ({ children }: { children: ReactNode }) => children
}));

afterEach(() => vi.unstubAllEnvs());

describe("Keycloak login rollout", () => {
  it.each(["oidc", "identity-bff"])("keeps the registration link before direct %s login is enabled", async (mode) => {
    vi.stubEnv("WEB_AUTH_MODE", mode);
    vi.stubEnv("WEB_DIRECT_KEYCLOAK_LOGIN_ENABLED", "");
    const page = await LoginPage({ searchParams: Promise.resolve({ returnUrl: "/checkout" }) });

    expect(renderToStaticMarkup(page)).toContain('href="/register?returnUrl=%2Fcheckout"');
  });

  it("forwards the return path when direct login is enabled", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("WEB_DIRECT_KEYCLOAK_LOGIN_ENABLED", "true");

    await expect(LoginPage({ searchParams: Promise.resolve({ returnUrl: "/checkout" }) }))
      .rejects.toMatchObject({ digest: expect.stringContaining("/api/auth/oidc/login?returnUrl=%2Fcheckout") });
  });

  it("hides the customer registration link on the staff fallback", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    vi.stubEnv("WEB_DIRECT_KEYCLOAK_LOGIN_ENABLED", "");
    const page = await LoginPage({ searchParams: Promise.resolve({ returnUrl: "/admin/orders" }) });

    expect(renderToStaticMarkup(page)).not.toContain("/register");
  });
});
