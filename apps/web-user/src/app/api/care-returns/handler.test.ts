import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
const auth = vi.hoisted(() => ({ credential: "5ec62d4a-0108-4da8-a562-a38debe807c5" as string | undefined, failure: false }));
vi.mock("@/lib/auth/customer-auth", () => ({ withCustomerAuth: (_: unknown, next: (credential?: string) => unknown) => auth.failure ? Response.json({ code: "AUTH_PROVIDER_UNAVAILABLE", message: "Auth unavailable" }, { status: 503, headers: { "set-cookie": "rotated=safe" } }) : next(auth.credential) }));
import { handleCareReturns } from "./handler";
import { parseCustomerIntakeCommand, parseCustomerIntakeReceipt } from "@/features/care-returns/intake-create-model";
const id = "5ec62d4a-0108-4da8-a562-a38debe807c5";
const fetcher = vi.fn();

const historyOrder = "11111111-1111-4111-8111-111111111111";
const historyPathParts = ["returns", "orders", historyOrder, "intakes"];
const historyFixture = { data: { contract_version: "care-customer-intakes.v1", order_id: historyOrder, observed_at: "2026-12-03T00:00:00Z", order_admission_state: "NOT_QUERIED", items: [], has_more: false } };
const historyRequest = (query = "") => new NextRequest(`http://localhost:3000/api/care-returns/${historyPathParts.join("/")}${query}`, { headers: { "x-user-id": "forged", "x-internal-token": "forged", authorization: "Bearer forged", cookie: "OMAMA_SESSION=forged" } });

describe("customer local intake history BFF", () => {
  beforeEach(() => { auth.credential = id; auth.failure = false; vi.stubEnv("CARE_RETURNS_ENABLED", "true"); vi.stubEnv("CARE_RETURN_OPTIONS_ENABLED", "false"); vi.stubEnv("CARE_RETURN_INTAKE_HISTORY_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); fetcher.mockReset(); vi.stubGlobal("fetch", fetcher); });
  afterEach(() => { auth.credential = id; auth.failure = false; vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("requires its independent gate and denies writes, forged parameters and bodies", async () => {
    vi.stubEnv("CARE_RETURN_INTAKE_HISTORY_ENABLED", ""); expect((await handleCareReturns(historyRequest(), historyPathParts)).status).toBe(404);
    vi.stubEnv("CARE_RETURN_INTAKE_HISTORY_ENABLED", "true");
    for (const query of ["?customer_id=forged", "?limit=1", "?after_intake_id=bad", `?after_intake_id=${id}&after_intake_id=${id}`, "?after_intake_id=%ZZ", `?after_intake_id=${"x".repeat(129)}`]) expect((await handleCareReturns(historyRequest(query), historyPathParts)).status).toBe(400);
    const body = historyRequest(); Object.defineProperty(body, "body", { value: new ReadableStream() });
    expect((await handleCareReturns(body, historyPathParts)).status).toBe(400);
    const write = new NextRequest("http://localhost:3000/api/care-returns", { method: "POST" });
    for (const path of [historyPathParts, ["returns"], [...historyPathParts, "retry"], [...historyPathParts, "cancel"]]) expect((await handleCareReturns(write, path)).status).toBe(404);
    auth.credential = undefined; expect((await handleCareReturns(historyRequest(), historyPathParts)).status).toBe(401);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards only trusted session/OIDC credentials and strict cursor queries", async () => {
    for (const mode of ["identity-bff", "oidc"]) {
      vi.stubEnv("WEB_AUTH_MODE", mode); fetcher.mockResolvedValue(Response.json(historyFixture));
      const response = await handleCareReturns(historyRequest(`?after_intake_id=${id}`), historyPathParts);
      expect(response.status).toBe(200); expect(await response.json()).toEqual(historyFixture); expect(response.headers.get("cache-control")).toBe("no-store");
      const [url, init] = fetcher.mock.calls.at(-1)!; expect(url).toBe(`http://identity.test/api/v1/care-returns-api/${historyPathParts.join("/")}?after_intake_id=${id}`);
      expect(init.headers.get(mode === "oidc" ? "authorization" : "cookie")).toBe(mode === "oidc" ? `Bearer ${id}` : `OMAMA_SESSION=${id}`);
      for (const header of ["x-user-id", "x-internal-token", "idempotency-key"]) expect(init.headers.get(header)).toBeNull();
      expect(init.body).toBeUndefined(); expect(init.redirect).toBe("manual");
    }
  });
  it("rejects private, ambiguous, wrong-order and oversized responses", async () => {
    for (const response of [Response.json({ data: { ...historyFixture.data, payload: "private" } }), Response.json({ data: { ...historyFixture.data, order_id: id } }), Response.json({ data: { ...historyFixture.data, order_admission_state: "CONFIRMED" } }), Response.json({ padding: "x".repeat(65537) }), new Response('{"data":{},"d\\u0061ta":{}}', { headers: { "content-type": "application/json" } }), new Response(null, { status: 307 }), Response.json(historyFixture, { status: 201 })]) {
      fetcher.mockResolvedValue(response); const result = await handleCareReturns(historyRequest(), historyPathParts);
      expect(result.status).toBe(502); expect(await result.text()).not.toContain("private");
    }
    fetcher.mockResolvedValue(Response.json({ data: { ...historyFixture.data, items: [{ intake_id: historyOrder, created_at: historyFixture.data.observed_at, local_state: "PENDING_LOCAL" }] } }));
    expect((await handleCareReturns(historyRequest(`?after_intake_id=${id}`), historyPathParts)).status).toBe(502);
  });
  it("keeps safe errors, throttling and auth failures without private upstream details", async () => {
    for (const status of [400, 401, 403, 404, 429, 502, 503]) {
      fetcher.mockResolvedValue(Response.json({ code: "PRIVATE_STATE", message: "private provider detail" }, { status, headers: { "retry-after": "5" } }));
      const result = await handleCareReturns(historyRequest(), historyPathParts); expect(result.status).toBe(status); expect(result.headers.get("retry-after")).toBe("5"); expect(await result.text()).not.toContain("PRIVATE_STATE");
    }
    fetcher.mockResolvedValue(Response.json({ code: "PRIVATE_STATE" }, { status: 409 })); expect((await handleCareReturns(historyRequest(), historyPathParts)).status).toBe(502);
    auth.failure = true; const result = await handleCareReturns(historyRequest(), historyPathParts);
    expect(result.status).toBe(503); expect(result.headers.get("cache-control")).toBe("no-store"); expect(await result.json()).toMatchObject({ requestId: expect.any(String), errors: [] });
  });
});
function post(body: object = { message: "Proof", expected_revision: 2 }, origin = "http://localhost:3000") {
  return new NextRequest(`http://localhost:3000/api/care-returns/returns/${id}/supplements`, { method: "POST", headers: { origin, "content-type": "application/json", "idempotency-key": "stable-return-key-12345", "x-user-id": "forged", "x-internal-token": "forged" }, body: JSON.stringify(body) });
}
describe("native Care Return relay", () => {
  beforeEach(() => { vi.stubEnv("CARE_RETURNS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1"); fetcher.mockReset(); vi.stubGlobal("fetch", fetcher); });
  afterEach(() => { auth.credential = id; vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("defaults closed and rejects creation, staff routes, forged queries and cross-site writes", async () => {
    vi.stubEnv("CARE_RETURNS_ENABLED", "false"); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(404);
    vi.stubEnv("CARE_RETURNS_ENABLED", "true");
    expect((await handleCareReturns(post(), ["returns"])).status).toBe(404);
    expect((await handleCareReturns(post(), ["admin", "returns"])).status).toBe(404);
    expect((await handleCareReturns(post(undefined, "https://evil.test"), ["returns", id, "supplements"])).status).toBe(403);
    for (const query of ["customer_id=forged", "page=1&page=2", "pageSize=101", "status=REFUNDED"]) expect((await handleCareReturns(new NextRequest(`http://localhost:3000/api/care-returns/returns?${query}`), ["returns"])).status).toBe(400);
    expect((await handleCareReturns(post({ purpose: "TICKET_ATTACHMENT" }), ["media", "upload-sessions"])).status).toBe(400);
    expect((await handleCareReturns(post({ expected_revision: 2, approved_amount_minor: 1 }), ["returns", id, "supplements"])).status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards session credentials and stable keys but no browser identity headers", async () => {
    fetcher.mockResolvedValue(Response.json({ messageId: id, message: "Proof", fileIds: [], occurredAt: "2026-11-30T00:00:00Z" }, { status: 201 }));
    const response = await handleCareReturns(post(), ["returns", id, "supplements"]);
    expect(response.status).toBe(201); const [url, init] = fetcher.mock.calls[0];
    expect(url).toBe(`http://identity.test/api/v1/care-returns-api/returns/${id}/supplements`);
    expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${id}`); expect(init.headers.get("origin")).toBe("http://localhost:3000");
    expect(init.headers.get("x-user-id")).toBeNull(); expect(init.headers.get("x-internal-token")).toBeNull();
    expect(init.headers.get("idempotency-key")).toBe("stable-return-key-12345"); expect(init.redirect).toBe("manual");
    expect(response.headers.get("cache-control")).toBe("no-store");
  });
  it("preserves replay/conflict/ownership statuses and bounds invalid responses", async () => {
    for (const status of [200, 404, 409, 429]) {
      fetcher.mockResolvedValue(Response.json({ code: "RESULT" }, { status, headers: { "retry-after": "4" } }));
      const response = await handleCareReturns(post(), ["returns", id, "supplements"]);
      expect(response.status).toBe(status); expect(response.headers.get("retry-after")).toBe("4");
    }
    for (const response of [new Response(null, { status: 307 }), Response.json(["invalid"]), Response.json({ large: "x".repeat(1048577) })]) {
      fetcher.mockResolvedValue(response); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(502);
    }
    fetcher.mockRejectedValue(new Error("offline")); expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(503);
  });
  it("supports OIDC credentials without forwarding browser cookies", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    fetcher.mockResolvedValue(Response.json({ items: [], total: 0, page: 1, pageSize: 20 }));
    const response = await handleCareReturns(new NextRequest("http://localhost:3000/api/care-returns/returns"), ["returns"]);
    expect(response.status).toBe(200);
    const headers = fetcher.mock.calls[0][1].headers as Headers;
    expect(headers.get("authorization")).toBe(`Bearer ${id}`); expect(headers.get("cookie")).toBeNull();
  });
  it("rejects missing sessions and oversized mutation bodies before forwarding", async () => {
    auth.credential = undefined;
    expect((await handleCareReturns(post(), ["returns", id, "supplements"])).status).toBe(401);
    auth.credential = id;
    expect((await handleCareReturns(post({ message: "x".repeat(65537), expected_revision: 2 }), ["returns", id, "supplements"])).status).toBe(413);
    expect(fetcher).not.toHaveBeenCalled();
  });
});

const optionsId = "11111111-1111-4111-8111-111111111111";
const optionsPathParts = ["returns", "orders", optionsId, "intake-options"];
const optionsFixtureLocal = { data: { contract_version: "care-return-options.v1", order_id: optionsId, captured_at: "2026-12-03T00:00:00Z", eligibility_expires_at: "2026-12-04T00:00:00Z", resolution: "RETURN_AND_REFUND", max_requested_lines: 50, max_evidence_files: 6, lines: [] } };
const optionsRequest = (query = "") => new NextRequest(`http://localhost:3000/api/care-returns/${optionsPathParts.join("/")}${query}`, { headers: { "x-user-id": "forged", "x-internal-token": "forged", authorization: "Bearer forged", cookie: "OMAMA_SESSION=forged" } });
describe("owner preparation BFF", () => {
  beforeEach(() => { auth.credential = id; vi.stubEnv("CARE_RETURNS_ENABLED", "true"); vi.stubEnv("CARE_RETURN_OPTIONS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); fetcher.mockReset(); vi.stubGlobal("fetch", fetcher); });
  afterEach(() => { auth.failure = false; vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("normalizes authentication resolution failures without losing no-store", async () => {
    auth.failure = true;
    const response = await handleCareReturns(optionsRequest(), optionsPathParts);
    expect(response.status).toBe(503); expect(response.headers.get("cache-control")).toBe("no-store");
    expect(await response.json()).toMatchObject({ code: "AUTH_PROVIDER_UNAVAILABLE", requestId: expect.any(String), errors: [] });
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("defaults off, rejects unexpected routes, bodies, queries and missing sessions", async () => {
    vi.stubEnv("CARE_RETURN_OPTIONS_ENABLED", ""); expect((await handleCareReturns(optionsRequest(), optionsPathParts)).status).toBe(404);
    vi.stubEnv("CARE_RETURN_OPTIONS_ENABLED", "true");
    for (const query of ["?customer_id=forged", "?page=1", "?x=1&x=2"]) expect((await handleCareReturns(optionsRequest(query), optionsPathParts)).status).toBe(400);
    const body = optionsRequest(); Object.defineProperty(body, "body", { value: new ReadableStream() });
    expect((await handleCareReturns(body, optionsPathParts)).status).toBe(400);
    for (const altered of [[...optionsPathParts, "retry"], ["returns", "orders", "bad", "intake-options"], ["returns"]]) {
      const post = new NextRequest("http://localhost:3000/api/care-returns", { method: "POST" });
      expect((await handleCareReturns(post, altered)).status).toBe(404);
    }
    auth.credential = undefined; expect((await handleCareReturns(optionsRequest(), optionsPathParts)).status).toBe(401);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("uses only trusted session/OIDC credentials with no-store and no redirects", async () => {
    for (const mode of ["identity-bff", "oidc"]) {
      vi.stubEnv("WEB_AUTH_MODE", mode); fetcher.mockResolvedValue(Response.json(optionsFixtureLocal));
      const response = await handleCareReturns(optionsRequest(), optionsPathParts); expect(response.status).toBe(200); expect(await response.json()).toEqual(optionsFixtureLocal);
      expect(response.headers.get("cache-control")).toBe("no-store");
      const [url, init] = fetcher.mock.calls.at(-1)!;
      expect(url).toBe(`http://identity.test/api/v1/care-returns-api/${optionsPathParts.join("/")}`);
      expect(init.headers.get("x-user-id")).toBeNull(); expect(init.headers.get("x-internal-token")).toBeNull();
      expect(init.headers.get("idempotency-key")).toBeNull(); expect(init.body).toBeUndefined(); expect(init.redirect).toBe("manual");
      expect(init.headers.get(mode === "oidc" ? "authorization" : "cookie")).toBe(mode === "oidc" ? `Bearer ${id}` : `OMAMA_SESSION=${id}`);
    }
  });
  it("fails closed on private, malformed, mismatched or unexpected responses", async () => {
    for (const response of [Response.json({ data: { ...optionsFixtureLocal.data, address: "private" } }), Response.json({ data: { ...optionsFixtureLocal.data, order_id: "foreign" } }), new Response('{"data":{},"data":{}}', { headers: { "content-type": "application/json" } }), Response.json(optionsFixtureLocal, { status: 201 }), new Response(null, { status: 307 }), Response.json({ large: "x".repeat(1048577) })]) {
      fetcher.mockResolvedValue(response); const result = await handleCareReturns(optionsRequest(), optionsPathParts);
      expect(result.status).toBe(502); expect(await result.text()).not.toContain("private");
    }
    for (const status of [400, 401, 403, 404, 409, 429, 502, 503]) {
      fetcher.mockResolvedValue(Response.json({ code: "PRIVATE_ORDER_STATE", message: "private address" }, { status, headers: { "retry-after": "5" } }));
      const result = await handleCareReturns(optionsRequest(), optionsPathParts); expect(result.status).toBe(status);
      expect(result.headers.get("retry-after")).toBe("5"); expect(await result.text()).not.toContain("PRIVATE_ORDER_STATE");
    }
    fetcher.mockRejectedValue(new Error("private upstream detail")); const result = await handleCareReturns(optionsRequest(), optionsPathParts);
    expect(result.status).toBe(503); expect(await result.text()).not.toContain("private upstream");
  });
});

const order = "11111111-1111-4111-8111-111111111111";
const caseId = "22222222-2222-4222-8222-222222222222";
const key = "original-intake-key-123456";
const command = `{\n "order_id":"${order}","requested_resolution":"RETURN_AND_REFUND","reason_code":"DAMAGED","customer_note":"giữ nguyên","lines":[{"order_line_id":"line-1","quantity":1}],"evidence_file_ids":[]}\n`;
const receipt = { data: { contract_version: "care-return-intake-receipt.v1", case_id: caseId, order_id: order, created_at: "2026-12-04T00:00:00.123456Z" } };
function request(body: string | Uint8Array = command, target = "/api/care-returns/returns/intakes") {
  return new NextRequest(`http://localhost:3000${target}`, { method: "POST", headers: { origin: "http://localhost:3000", "content-type": "application/json", "idempotency-key": key, "x-user-id": "forged", "x-internal-token": "forged", authorization: "Bearer forged", cookie: "OMAMA_SESSION=forged", "x-permissions": "forged" }, body: body as BodyInit });
}
const run = (req = request()) => handleCareReturns(req, ["returns", "intakes"]);
describe("admitted customer intake write relay", () => {
  beforeEach(() => {
    auth.credential = "33333333-3333-4333-8333-333333333333"; auth.failure = false; fetcher.mockReset(); vi.stubGlobal("fetch", fetcher);
    for (const flag of ["CARE_RETURNS_ENABLED", "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED"]) vi.stubEnv(flag, "true");
    vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
    vi.stubEnv("WEB_OIDC_ISSUER", "https://issuer.test"); vi.stubEnv("WEB_OIDC_CLIENT_ID", "test-web"); vi.stubEnv("WEB_OIDC_COOKIE_SECRET", "s".repeat(32));
  });
  afterEach(() => { auth.credential = id; auth.failure = false; vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("keeps write/history gates closed, rejects aliases, legacy routes, queries and CSRF", async () => {
    for (const flag of ["CARE_RETURNS_ENABLED", "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED"]) {
      vi.stubEnv(flag, "false"); expect((await run()).status).toBe(404); vi.stubEnv(flag, "true");
    }
    const cross = request(); cross.headers.set("origin", "https://foreign.test"); expect((await run(cross)).status).toBe(403);
    vi.stubEnv("WEB_PUBLIC_URL", "invalid"); const broken = await run(); expect(broken.status).toBe(500); expect(broken.headers.get("cache-control")).toBe("no-store"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000");
    for (const query of ["?customer_id=forged", "?retry=1"]) expect((await run(request(command, "/api/care-returns/returns/intakes" + query))).status).toBe(400);
    expect((await run(request(command, "/api/care-returns/returns/%69ntakes"))).status).toBe(404);
    expect((await handleCareReturns(request(), ["returns"])).status).toBe(404);
    expect((await handleCareReturns(request(), ["returns", "intakes", "retry"])).status).toBe(404);
    auth.credential = undefined; expect((await run()).status).toBe(401); expect(fetcher).not.toHaveBeenCalled();
  });
  it("preserves the original UTF-8 command and key with one fetch per attempt, not caller credentials", async () => {
    for (const mode of ["identity-bff", "oidc"]) {
      vi.stubEnv("WEB_AUTH_MODE", mode);
      for (const status of [201, 200]) {
        // withCustomerAuth is mocked; credentialHeaders still exercises both credential transports.
        fetcher.mockResolvedValue(Response.json(receipt, { status })); const before = fetcher.mock.calls.length;
        const response = await run(); expect(response.status).toBe(status); expect(await response.json()).toEqual(receipt);
        expect(response.headers.get("cache-control")).toBe("no-store"); expect(fetcher).toHaveBeenCalledTimes(before + 1);
        const [url, init] = fetcher.mock.calls.at(-1)!;
        expect(url).toBe("http://identity.test/api/v1/care-returns-api/returns/intakes"); expect(init.body).toBe(command); expect(init.method).toBe("POST");
        expect(init.headers.get("idempotency-key")).toBe(key); expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
        expect(init.headers.get(mode === "oidc" ? "authorization" : "cookie")).toBe(mode === "oidc" ? `Bearer ${auth.credential}` : `OMAMA_SESSION=${auth.credential}`);
        for (const name of ["x-user-id", "x-internal-token", "x-permissions"]) expect(init.headers.get(name)).toBeNull();
      }
    }
  });
  it("validates the closed bounded original command without writes", async () => {
    for (const body of ["{}", command + "{}", command.replace('"quantity":1', '"quantity":1,"quantity":1'), command.replace('"quantity":1', '"quantity":1.0'), command.replace('"quantity":1', '"quantity":1e0'), command.replace('"quantity":1', '"quantity":2147483648'), command.replace('"customer_note":', '"customer_id":"forged","customer_note":'), command.replace('"evidence_file_ids":[]', '"evidence_file_ids":null'), command.replace("DAMAGED", "ế".repeat(17)), command.replace('"order_line_id":', '"Order_line_id":'), command.replace(order, "00000000-0000-0000-0000-000000000000"), new Uint8Array([255])]) {
      expect((await run(request(body))).status).toBe(400);
    }
    expect((await run(request(" ".repeat(65537)))).status).toBe(413);
    for (const media of ["text/plain", "application/json; broken", "application/json; charset=latin1"]) { const req = request(); req.headers.set("content-type", media); expect((await run(req)).status).toBe(415); }
    const duplicate = request(); duplicate.headers.append("idempotency-key", key); expect((await run(duplicate)).status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("rejects private, wrong-order, duplicate, invalid-time or oversized success receipts", async () => {
    for (const response of [Response.json({ data: { ...receipt.data, order_id: caseId } }), Response.json({ data: { ...receipt.data, customer_id: "private" } }), Response.json({ data: { ...receipt.data, created_at: "2026-02-30T00:00:00Z" } }), Response.json({ data: { ...receipt.data, case_id: "00000000-0000-0000-0000-000000000000" } }), new Response('{"data":{},"d\\u0061ta":{}}', { headers: { "content-type": "application/json" } }), new Response(JSON.stringify(receipt) + "{}", { headers: { "content-type": "application/json" } }), Response.json({ padding: "x".repeat(65537) }), new Response(new Uint8Array([255]), { headers: { "content-type": "application/json" } })]) {
      fetcher.mockResolvedValue(response); const out = await run(); expect(out.status).toBe(502); expect(await out.text()).not.toContain("private");
    }
  });
  it("sanitizes uncertain failures, never follows redirects/retries, and keeps auth cookies", async () => {
    for (const status of [400, 401, 403, 404, 409, 413, 415, 429, 500, 502, 503, 202, 307]) {
      fetcher.mockResolvedValue(new Response("private provider secret", { status, headers: { "set-cookie": "private-cookie", "location": "https://foreign.test", "retry-after": "5" } }));
      const before = fetcher.mock.calls.length; const out = await run(); expect(out.status).toBe(status === 202 || status === 307 ? 502 : status); expect(fetcher).toHaveBeenCalledTimes(before + 1);
      expect(out.headers.get("set-cookie")).toBeNull(); expect(out.headers.get("location")).toBeNull(); expect(await out.text()).not.toContain("private provider");
    }
    fetcher.mockRejectedValue(new Error("lost acknowledgement")); const before = fetcher.mock.calls.length;
    expect((await run()).status).toBe(503); expect(fetcher).toHaveBeenCalledTimes(before + 1);
    auth.failure = true; const out = await run(); expect(out.status).toBe(503); expect(out.headers.get("set-cookie")).toBe("rotated=safe"); expect(out.headers.get("cache-control")).toBe("no-store"); expect(await out.json()).toMatchObject({ code: "AUTH_PROVIDER_UNAVAILABLE", requestId: expect.any(String), errors: [] });
  });
  it("keeps parser limits and receipt binding aligned with the native command", () => {
    expect(parseCustomerIntakeCommand(command).order_id).toBe(order);
    expect(parseCustomerIntakeReceipt(JSON.stringify(receipt), order)).toEqual(receipt.data);
    expect(() => parseCustomerIntakeCommand(command.replace('"customer_note":', '"customer_n\\u006fte":"duplicate","customer_note":'))).toThrow();
    expect(() => parseCustomerIntakeCommand(command.replace('"lines":[{"order_line_id":"line-1","quantity":1}]', `"lines":[${Array.from({ length: 51 }, (_, i) => `{"order_line_id":"line-${i}","quantity":1}`).join(",")}]`))).toThrow();
  });
});
