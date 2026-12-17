import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import LoginPage from "./page";

vi.mock("@/components/layout/auth-page", () => ({
  AuthPage: ({ children }: { children: ReactNode }) => children
}));

afterEach(() => vi.unstubAllEnvs());

describe("Keycloak direct login", () => {
  it.each(["oidc", "identity-bff"])("redirects %s login straight to the auth endpoint with returnUrl", async (mode) => {
    vi.stubEnv("WEB_AUTH_MODE", mode);

    await expect(LoginPage({ searchParams: Promise.resolve({ returnUrl: "/checkout" }) }))
      .rejects.toMatchObject({ digest: expect.stringContaining("/api/auth/oidc/login?returnUrl=%2Fcheckout") });
  });

  it("keeps the fallback registration link when callback returns an error", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    const page = await LoginPage({ searchParams: Promise.resolve({ returnUrl: "/checkout", error: "access_denied" }) });

    expect(renderToStaticMarkup(page)).toContain('href="/register?returnUrl=%2Fcheckout"');
  });

  it("hides the customer registration link on the staff error fallback", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    const page = await LoginPage({ searchParams: Promise.resolve({ returnUrl: "/admin/orders", error: "access_denied" }) });

    expect(renderToStaticMarkup(page)).not.toContain("/register");
  });
});
