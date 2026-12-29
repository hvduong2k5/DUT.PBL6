import { NextRequest, NextResponse } from "next/server";
import { describe, expect, it } from "vitest";
import { clearAccessTokenCookies, readAccessTokenCookie, setAccessTokenCookies } from "./access-token-cookie";

const options = { httpOnly: true, sameSite: "lax" as const, secure: true, path: "/", maxAge: 300 };

function roundTrip(token: string) {
  const response = NextResponse.json({});
  setAccessTokenCookies(response, token, options);
  const header = response.cookies.getAll().filter((cookie) => cookie.value).map((cookie) => `${cookie.name}=${cookie.value}`).join("; ");
  const request = new NextRequest("https://web.test/", { headers: header ? { Cookie: header } : {} });
  return { response, request };
}

describe("access token cookie chunking", () => {
  it("keeps a small token in the single base cookie", () => {
    const { response, request } = roundTrip("a.b.c");
    expect(response.cookies.get("oma_access_token.1")?.value).toBe("");
    expect(readAccessTokenCookie(request.cookies)).toBe("a.b.c");
  });

  it("splits a token above the cookie limit and reassembles it", () => {
    const token = "x".repeat(4299);
    const { response, request } = roundTrip(token);
    expect(response.cookies.get("oma_access_token")?.value.length).toBeLessThan(4000);
    expect(response.cookies.get("oma_access_token.1")?.value.length).toBeGreaterThan(0);
    expect(readAccessTokenCookie(request.cookies)).toBe(token);
  });

  it("expires unused chunks so a shorter token never inherits stale parts", () => {
    const { response } = roundTrip("short");
    expect(response.cookies.get("oma_access_token.1")?.maxAge).toBe(0);
  });

  it("rejects a token that cannot fit in the chunk budget", () => {
    expect(() => setAccessTokenCookies(NextResponse.json({}), "x".repeat(3500 * 6 + 1), options)).toThrow();
  });

  it("returns undefined when no base cookie exists and expires every chunk on clear", () => {
    expect(readAccessTokenCookie(new NextRequest("https://web.test/").cookies)).toBeUndefined();
    const response = NextResponse.json({});
    clearAccessTokenCookies(response, options);
    expect(response.cookies.getAll().every((cookie) => cookie.maxAge === 0 && cookie.value === "")).toBe(true);
  });
});
