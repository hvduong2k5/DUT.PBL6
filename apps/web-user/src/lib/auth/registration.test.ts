import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { registerAutoSession } from "./registration";

const original = { ...process.env };
const sessionId = "11111111-1111-4111-8111-111111111111";

beforeEach(() => Object.assign(process.env, {
  WEB_AUTH_MODE: "identity-bff",
  WEB_PUBLIC_URL: "https://shop.example.test",
  IDENTITY_UPSTREAM_URL: "https://gateway.example.test/api/v1"
}));
afterEach(() => {
  vi.unstubAllGlobals();
  for (const key of ["WEB_AUTH_MODE", "WEB_PUBLIC_URL", "IDENTITY_UPSTREAM_URL"]) {
    if (original[key] === undefined) delete process.env[key];
    else process.env[key] = original[key];
  }
});

function autoSessionRequest() {
  return new NextRequest("https://shop.example.test/api/auth/password-session", {
    method: "POST",
    headers: { Origin: "https://shop.example.test", "Content-Type": "application/json" },
    body: JSON.stringify({ email: "user@example.test", password: "secret-password" })
  });
}

describe("register auto-session", () => {
  it("creates the Identity BFF session cookie from the password-session response", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({
      success: true,
      data: { sessionId, accessToken: "server-side-only", tokenType: "Bearer" }
    }));
    vi.stubGlobal("fetch", fetcher);

    const response = await registerAutoSession(autoSessionRequest());

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toEqual({ authenticated: true });
    expect(fetcher.mock.calls[0][0]).toContain("/public/auth/password-session");
    expect(JSON.parse(fetcher.mock.calls[0][1].body)).toEqual({
      email: "user@example.test", password: "secret-password", clientType: "web"
    });
    const cookie = response.headers.get("set-cookie") ?? "";
    expect(cookie).toContain(`OMAMA_SESSION=${sessionId}`);
    expect(cookie).toContain("HttpOnly");
    expect(cookie).not.toContain("server-side-only");
  });

  it("does not set a session cookie when Identity rejects the credentials", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(
      { success: false, code: "BAD_REQUEST", message: "Email hoặc mật khẩu không chính xác." },
      { status: 400 }
    )));

    const response = await registerAutoSession(autoSessionRequest());

    expect(response.status).toBe(401);
    expect(response.headers.get("set-cookie") ?? "").not.toContain(`OMAMA_SESSION=${sessionId}`);
  });
});
