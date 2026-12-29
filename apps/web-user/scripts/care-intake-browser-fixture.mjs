// Local UI/BFF fault fixture only. This is NOT Identity, Care or Order acceptance.
import http from "node:http";
import { pathToFileURL } from "node:url";

export const fixtureIntake = "11111111-1111-4111-8111-111111111111";
const principal = "22222222-2222-4222-8222-222222222222";
const sessions = { staff: "33333333-3333-4333-8333-333333333333", view: "44444444-4444-4444-8444-444444444444", expired: "55555555-5555-4555-8555-555555555555" };
export function createCareIntakeFixture(webOrigin) {
  const web = new URL(webOrigin);
  if (web.protocol !== "http:" || web.hostname !== "127.0.0.1" || web.pathname !== "/" || web.search || web.hash || web.username || web.password) throw new Error("Loopback test Web origin required");
  let status; let scenario = "lost-ack"; let attempts = []; let expired = false; let effects = 0; let trustedHeadersOnly = true;
  const fail = (response, code, error) => send(response, code, { code: error, message: "Synthetic test failure", requestId: "fixture-request", errors: [] });
  function send(response, code, data) { response.writeHead(code, { "Content-Type": "application/json", "Cache-Control": "no-store" }); response.end(JSON.stringify(data)); }
  const server = http.createServer(async (request, response) => {
    try {
      const url = new URL(request.url, "http://127.0.0.1");
      if (request.method === "GET" && url.pathname === "/fixture") {
        response.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store" });
        response.end(`<h1>Care intake UI fixture — synthetic only</h1><p>No real Identity, Care, Order or money movement.</p><p>Intake: ${fixtureIntake}</p><a href="/fixture/start?mode=staff&scenario=lost-ack">Staff: lost acknowledgement</a><br><a href="/fixture/start?mode=staff&scenario=review">Staff: reviewed retry</a><br><a href="/fixture/start?mode=view">View only</a><br><a href="/fixture/confirm">Confirm synthetic job, then return</a><br><a href="/fixture/expire">Expire synthetic session</a>`); return;
      }
      if (request.method === "GET" && url.pathname === "/fixture/start") {
        const mode = url.searchParams.get("mode"); if (!Object.hasOwn(sessions, mode)) return fail(response, 400, "INVALID_MODE");
        scenario = url.searchParams.get("scenario") === "review" ? "review" : "lost-ack"; expired = mode === "expired"; attempts = []; effects = 0; trustedHeadersOnly = true;
        status = scenario === "review" ? { case_id: fixtureIntake, status: "REVIEW_REQUIRED", revision: 9, attempts: 8, next_attempt_at: new Date().toISOString(), failure_code: "RETRY_EXHAUSTED" } : undefined;
        // API-only synthetic cookie leaves any root-path cookie intact; ten-minute TTL.
        response.writeHead(302, { Location: web.origin+"/admin/care/returns", "Set-Cookie": `OMAMA_SESSION=${sessions[mode]}; HttpOnly; SameSite=Lax; Path=/api; Max-Age=600`, "Cache-Control": "no-store" }); response.end(); return;
      }
      if (request.method === "GET" && url.pathname === "/fixture/confirm") {
        if (status) status = { ...status, status: "CONFIRMED", revision: status.revision+1, confirmed_at: new Date().toISOString() };
        if (status) delete status.failure_code;
        response.writeHead(302, { Location: web.origin+"/admin/care/returns", "Cache-Control": "no-store" }); response.end(); return;
      }
      if (request.method === "GET" && url.pathname === "/fixture/expire") { expired = true; response.writeHead(302, { Location: web.origin+"/admin/care/returns" }); response.end(); return; }
      if (request.method === "GET" && url.pathname === "/fixture/receipts") {
        // No raw reason/key: expose only byte-identity and effect-count assertions.
        return send(response, 200, { calls: attempts.length, identical_replay: attempts.length < 2 || attempts.every(value => value.body === attempts[0].body && value.key === attempts[0].key && value.path === attempts[0].path), trusted_headers_only: trustedHeadersOnly, effects, status: status?.status ?? "ABSENT" });
      }
      const cookie = (request.headers.cookie ?? "").split(";").map(value => value.trim());
      const mode = Object.entries(sessions).find(([, session]) => cookie.includes(`OMAMA_SESSION=${session}`))?.[0];
      if (!mode || mode === "expired" || expired) return fail(response, 401, "UNAUTHENTICATED");
      if (url.pathname.startsWith("/api/v1/admin/care-returns-api/")) {
        if (["authorization", "x-internal-token", "x-user-id"].some(name => request.headers[name]) || cookie.length !== 1) trustedHeadersOnly = false;
      }
      if (url.pathname === "/api/v1/public/auth/session") return send(response, 200, { success: true, data: { authenticated: true, principalId: principal, expiresAt: new Date(Date.now()+600000).toISOString() } });
      if (url.pathname === "/api/v1/users/me") return send(response, 200, { success: true, data: { principalId: principal, principalType: "EMPLOYEE", provisioningStatus: "ACTIVE", email: "care-fixture@example.test", displayName: "Synthetic Care employee", roles: [], permissions: ["RETURN_CASE_VIEW", ...(mode === "staff" ? ["RETURN_CASE_REVIEW"] : [])] } });
      if (request.method === "GET" && url.pathname === "/api/v1/admin/care-returns-api/cases") return send(response, 200, { items: [], total: 0 });
      const path = `/api/v1/admin/care-returns-api/intakes/${fixtureIntake}/cancellation`;
      if (request.method === "GET" && url.pathname === path) return status ? send(response, 200, { data: status }) : fail(response, 404, "NOT_FOUND");
      if (request.method === "POST" && [path, path+"/retry"].includes(url.pathname)) {
        if (mode !== "staff" || request.headers.origin !== web.origin) return fail(response, 403, "FORBIDDEN");
        if (url.search) return fail(response, 400, "INVALID_QUERY");
        const chunks = []; let size = 0;
        for await (const chunk of request) { size += chunk.length; if (size > 8192) return fail(response, 413, "REQUEST_TOO_LARGE"); chunks.push(chunk); }
        const body = Buffer.concat(chunks).toString("utf8"); const parsed = JSON.parse(body); const key = request.headers["idempotency-key"];
        if (typeof key !== "string" || !/^[!-~]{16,128}$/u.test(key) || !parsed || typeof parsed !== "object" || Array.isArray(parsed) || typeof parsed.reason !== "string" || !parsed.reason.trim()) return fail(response, 400, "INVALID_ARGUMENT");
        if (attempts.length && (body !== attempts[0].body || key !== attempts[0].key || url.pathname !== attempts[0].path)) return fail(response, 409, "IDEMPOTENCY_CONFLICT");
        if (!attempts.length && status?.status === "CONFIRMED") return fail(response, 409, "TERMINAL_STATE");
        if (!attempts.length && scenario === "review" && (url.pathname !== path+"/retry" || parsed.expected_revision !== 9)) return fail(response, 409, "REVISION_CONFLICT");
        if (!attempts.length) effects++;
        attempts.push({ body, key, path: url.pathname });
        status = status?.status === "CONFIRMED" ? status : { case_id: fixtureIntake, status: "PENDING", revision: scenario === "review" ? 10 : 1, attempts: 0, next_attempt_at: new Date().toISOString() };
        if (scenario === "lost-ack" && attempts.length === 1) { response.setHeader("Retry-After", "1"); return fail(response, 503, "CARE_UPSTREAM_UNAVAILABLE"); }
        return send(response, status.status === "CONFIRMED" ? 200 : 202, { data: status });
      }
      fail(response, 404, "NOT_FOUND");
    } catch { fail(response, 400, "INVALID_ARGUMENT"); }
  });
  return server;
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  if (process.env.CARE_BROWSER_FIXTURE !== "true") throw new Error("Explicit CARE_BROWSER_FIXTURE=true required; local tests only");
  const server = createCareIntakeFixture(process.env.CARE_BROWSER_WEB_ORIGIN);
  server.listen(0, "127.0.0.1", () => console.log(`Care browser fixture: http://127.0.0.1:${server.address().port}/fixture`));
  for (const signal of ["SIGINT", "SIGTERM"]) process.once(signal, () => server.close(() => process.exit(0)));
}
