// Synthetic loopback-only Identity/Care boundary for manual browser checks.
// Never import this module from application routes or use real credentials/data.
import { createServer } from "node:http";

export const fixtureOrder = "11111111-1111-4111-8111-111111111111";
const owner = "22222222-2222-4222-8222-222222222222";
const customer = "33333333-3333-4333-8333-333333333333";
const caseId = "44444444-4444-4444-8444-444444444444";
const session = "55555555-5555-4555-8555-555555555555";
export const createScenarios = ["success", "lost-ack", "uncertain", "retained"];

export function createCustomerReturnFixture(webOrigin, scenario = "lost-ack") {
  const web = new URL(webOrigin);
  if (web.protocol !== "http:" || web.hostname !== "127.0.0.1" || !web.port || web.pathname !== "/" || web.search || web.hash || web.username || web.password || !createScenarios.includes(scenario)) throw new Error("Named scenario and numeric loopback Web origin required");
  let original; let receipt; let attempts = 0; let effects = 0; let sameOriginal = true; let trustedOnly = true;
  let expired = false;
  const send = (response, code, value) => { response.writeHead(code, { "Content-Type": "application/json", "Cache-Control": "no-store" }); response.end(JSON.stringify(value)); };
  const fail = (response, code, value) => send(response, code, { code: value, message: "Synthetic fixture response", requestId: "return-create-fixture", errors: [] });
  const diagnostics = () => ({ scenario, attempts, effects, identical_replay: sameOriginal, trusted_headers_only: trustedOnly, local_state: receipt ? "CASE_COMMITTED" : scenario === "retained" ? "CANCELLED_LOCAL" : "ABSENT", expired });
  const server = createServer(async (request, response) => {
    try {
      const url = new URL(request.url, "http://127.0.0.1");
      if (request.method === "GET" && url.pathname === "/fixture") {
        response.writeHead(200, { "Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store" });
        response.end(`<h1>Customer Return browser fixture — synthetic only</h1><p>No real account, Order, Care, storage or money movement.</p><p>Scenario: ${scenario}</p><p>Order: ${fixtureOrder}</p><a href="/fixture/start">Open customer create form</a><p><a href="/fixture/receipts">Read safe diagnostics</a></p><p><a href="/fixture/expire">Expire synthetic session</a></p>`); return;
      }
      if (request.method === "GET" && url.pathname === "/fixture/start") {
        // API-only short-lived synthetic cookie; never reset admission evidence.
        response.writeHead(302, { Location: web.origin + "/care/returns/create", "Set-Cookie": `OMAMA_SESSION=${session}; HttpOnly; SameSite=Lax; Path=/api; Max-Age=600`, "Cache-Control": "no-store" }); response.end(); return;
      }
      if (request.method === "GET" && url.pathname === "/fixture/receipts") return send(response, 200, diagnostics());
      if (request.method === "GET" && url.pathname === "/fixture/expire") {
        expired = true; response.writeHead(302, { Location: web.origin + "/care/returns/create", "Cache-Control": "no-store" }); response.end(); return;
      }
      const cookies = (request.headers.cookie ?? "").split(";").map(value => value.trim());
      if (expired || !cookies.includes(`OMAMA_SESSION=${session}`)) return fail(response, 401, "UNAUTHENTICATED");
      if (url.pathname.startsWith("/api/v1/care-returns-api/")) {
        if (cookies.length !== 1 || ["authorization", "x-internal-token", "x-user-id"].some(name => request.headers[name])) trustedOnly = false;
      }
      if (request.method === "GET" && url.pathname === "/api/v1/public/auth/session") return send(response, 200, { success: true, data: { authenticated: true, principalId: owner, expiresAt: new Date(Date.now() + 600000).toISOString() } });
      if (request.method === "GET" && url.pathname === "/api/v1/users/me") return send(response, 200, { success: true, data: { principalId: owner, principalType: "CUSTOMER", provisioningStatus: "ACTIVE", email: "synthetic@example.test", roles: [], permissions: [] } });
      if (request.method === "GET" && url.pathname === "/api/v1/customer-api/profile") return send(response, 200, { id: customer, user_id: owner, status: "ACTIVE", full_name: "Synthetic Return customer" });
      const prefix = `/api/v1/care-returns-api/returns/orders/${fixtureOrder}/`;
      if (request.method === "GET" && url.pathname === prefix + "intakes") return send(response, 200, { data: {
        contract_version: "care-customer-intakes.v1", order_id: fixtureOrder, observed_at: new Date().toISOString(), order_admission_state: "NOT_QUERIED",
        items: receipt || scenario === "retained" ? [{ intake_id: caseId, created_at: receipt?.data.created_at ?? new Date().toISOString(), local_state: receipt ? "CASE_COMMITTED" : "CANCELLED_LOCAL", ...(receipt ? { case_id: caseId } : {}) }] : [], has_more: false
      } });
      if (request.method === "GET" && url.pathname === prefix + "intake-options") return send(response, 200, { data: {
        contract_version: "care-return-options.v1", order_id: fixtureOrder, captured_at: new Date().toISOString(), eligibility_expires_at: new Date(Date.now() + 600000).toISOString(), resolution: "RETURN_AND_REFUND", max_requested_lines: 50, max_evidence_files: 6,
        lines: [{ order_line_id: "line-1", sku: "SYNTHETIC-OCOP", product_name: "Synthetic OCOP product", purchased_quantity: 3, order_reported_available_quantity: 2 }]
      } });
      if (request.method === "POST" && url.pathname === "/api/v1/care-returns-api/returns/intakes") {
        if (url.search || request.headers.origin !== web.origin) return fail(response, 403, "FORBIDDEN");
        const chunks = []; let size = 0;
        for await (const chunk of request) { size += chunk.length; if (size > 65536) return fail(response, 413, "REQUEST_TOO_LARGE"); chunks.push(chunk); }
        const body = Buffer.concat(chunks).toString("utf8"); const key = request.headers["idempotency-key"]; const parsed = JSON.parse(body);
        if (typeof key !== "string" || !/^[!-~]{16,128}$/u.test(key) || parsed?.order_id !== fixtureOrder || parsed.requested_resolution !== "RETURN_AND_REFUND" || parsed.reason_code !== "DAMAGED" || !Array.isArray(parsed.lines) || parsed.lines.length !== 1 || parsed.lines[0].order_line_id !== "line-1" || ![1, 2].includes(parsed.lines[0].quantity) || !Array.isArray(parsed.evidence_file_ids) || parsed.evidence_file_ids.length) return fail(response, 400, "INVALID_ARGUMENT");
        if (original && (original.body !== body || original.key !== key)) { sameOriginal = false; return fail(response, 409, "IDEMPOTENCY_CONFLICT"); }
        if (scenario === "retained") return fail(response, 409, "RETAINED_INTAKE");
        if (!original) { original = { body, key }; effects++; receipt = { data: { contract_version: "care-return-intake-receipt.v1", case_id: caseId, order_id: fixtureOrder, created_at: new Date().toISOString() } }; }
        attempts++;
        if (scenario === "uncertain" || scenario === "lost-ack" && attempts === 1) { response.setHeader("Retry-After", "1"); return fail(response, 503, "CARE_UPSTREAM_UNAVAILABLE"); }
        return send(response, attempts === 1 ? 201 : 200, receipt);
      }
      fail(response, 404, "NOT_FOUND");
    } catch { fail(response, 400, "INVALID_ARGUMENT"); }
  });
  return server;
}
