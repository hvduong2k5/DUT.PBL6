import type { NextResponse } from "next/server";

export const ACCESS_TOKEN_COOKIE_NAME = "oma_access_token";

// Browsers drop any single cookie above ~4096 bytes (name + value). Staff access
// tokens carry every permission grant and can exceed that, so the token is split
// across `oma_access_token`, `oma_access_token.1`, ... Small tokens still use the
// single base cookie, exactly as before.
const CHUNK_SIZE = 3500;
const MAX_CHUNKS = 6;

type CookieReader = { get(name: string): { value: string } | undefined };
type CookieOptions = { httpOnly: boolean; sameSite: "lax" | "strict" | "none"; secure: boolean; path: string; maxAge?: number };

const chunkName = (index: number) => (index === 0 ? ACCESS_TOKEN_COOKIE_NAME : `${ACCESS_TOKEN_COOKIE_NAME}.${index}`);

export function readAccessTokenCookie(cookies: CookieReader): string | undefined {
  const first = cookies.get(chunkName(0))?.value;
  if (first === undefined) return undefined;
  let token = first;
  for (let index = 1; index < MAX_CHUNKS; index += 1) {
    const part = cookies.get(chunkName(index))?.value;
    if (part === undefined) break;
    token += part;
  }
  return token;
}

export function setAccessTokenCookies(response: NextResponse, token: string, options: CookieOptions) {
  if (token.length > CHUNK_SIZE * MAX_CHUNKS) throw new Error("Access token is too large for cookie storage");
  for (let index = 0; index < MAX_CHUNKS; index += 1) {
    const part = token.slice(index * CHUNK_SIZE, (index + 1) * CHUNK_SIZE);
    // Unused indexes are expired so a shorter token never inherits stale chunks.
    if (index === 0 || part) response.cookies.set(chunkName(index), part, options);
    else response.cookies.set(chunkName(index), "", { ...options, maxAge: 0 });
  }
}

export function clearAccessTokenCookies(response: NextResponse, options: CookieOptions) {
  for (let index = 0; index < MAX_CHUNKS; index += 1) response.cookies.set(chunkName(index), "", { ...options, maxAge: 0 });
}
