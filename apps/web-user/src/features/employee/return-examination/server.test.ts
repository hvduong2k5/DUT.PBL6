import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.hoisted(() => vi.resetModules());
vi.mock("@/features/employee/auth/server", () => ({requireEmployeeSession: vi.fn(), EmployeeAuthorizationError: class extends Error { constructor(readonly status: number, readonly code: string) { super(code); } }}));
import { requireEmployeeSession, EmployeeAuthorizationError } from "@/features/employee/auth/server";
import { handleReturnExamination } from "../return-goods/server";
import { GET, POST } from "@/app/api/admin/return-goods/[...path]/route";
import { context as goodsContext, examination as goodsReceipt, ownerID as goodsOwner, requestID as goodsID, lineID as goodsLine } from "./fixture.test-data";
const fetchMock = vi.fn();

describe("dedicated warehouse examination Web relay", () => {
  const path = ["requests", goodsID, "examination"], url = `http://localhost:3000/api/admin/return-goods/requests/${goodsID}/examination`;
  const command = { scope_hash: goodsContext.registration.scope_hash, goods_receipt_id: goodsContext.goods_receipt.receipt_id, lines: [{ case_line_id: goodsLine, intact_quantity: 1, damaged_quantity: 0, undetermined_quantity: 0 }], reason: "Counted" };
  const req = (body?: string, suffix = "", origin = "http://localhost:3000") => new NextRequest(url + suffix, { method: body === undefined ? "GET" : "POST", headers: { Cookie: `OMAMA_SESSION=${goodsID}; private=secret`, Authorization: "Bearer forged", "X-User-Id": "forged", Origin: origin, "Content-Type": "application/json", "Idempotency-Key": "return-goods-original-key" }, ...(body === undefined ? {} : { body }) });
  beforeEach(() => {
    vi.clearAllMocks(); vi.stubEnv("ADMIN_RETURN_EXAMINATIONS_ENABLED", "true"); vi.stubEnv("ADMIN_RETURN_GOODS_ENABLED", "false"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue({ employee: { employeeId: goodsOwner }, permissions: ["RETURN_GOODS_INSPECTION_VIEW", "RETURN_GOODS_INSPECT"] } as never); vi.stubGlobal("fetch", fetchMock);
  });
  afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });
  it("requires dedicated gate, employee, receiving permission, same origin and closed canonical route", async () => {
    vi.stubEnv("ADMIN_RETURN_EXAMINATIONS_ENABLED", "false"); expect((await handleReturnExamination(req(), path)).status).toBe(404); vi.stubEnv("ADMIN_RETURN_EXAMINATIONS_ENABLED", "true");
    expect((await handleReturnExamination(req(undefined, "?warehouse_id=forged"), path)).status).toBe(400);
    expect((await handleReturnExamination(req("{}", "", "https://evil.test"), path)).status).toBe(403);
    expect((await handleReturnExamination(req(), [...path, "retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"] } as never); expect((await handleReturnExamination(req(), path)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_GOODS_INSPECTION_VIEW"] } as never); expect((await handleReturnExamination(req(JSON.stringify(command)), path)).status).toBe(403);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("preserves original bytes/key and trusted cookie only, validates response and strips cookies", async () => {
    const body = `  ${JSON.stringify(command)}\n`; fetchMock.mockResolvedValue(Response.json({ data: goodsReceipt }, { status: 201, headers: { "Set-Cookie": "secret" } }));
    const result = await handleReturnExamination(req(body), path); expect(result.status).toBe(201); expect(await result.json()).toEqual({ data: goodsReceipt }); expect(result.headers.get("set-cookie")).toBeNull();
    const [target, init] = fetchMock.mock.calls[0]; expect(target).toBe(`http://identity.test/api/v1/admin/return-goods-api/${path.join("/")}`); expect(init.body).toBe(body); expect(init.headers.get("idempotency-key")).toBe("return-goods-original-key"); expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${goodsID}`); expect(init.redirect).toBe("manual");
    for (const name of ["authorization", "x-user-id", "x-internal-token"]) expect(init.headers.get(name)).toBeNull();
    fetchMock.mockResolvedValue(Response.json({ data: goodsContext })); expect((await handleReturnExamination(req(), path)).status).toBe(200);
  });
  it("rejects forged/duplicate/oversized commands and foreign/private/malformed receipts", async () => {
    for (const body of ["{}", JSON.stringify(command).replace('"reason":"Counted"', '"reason":"Counted","reason":"Changed"'), JSON.stringify({ ...command, warehouse_id: goodsID }), JSON.stringify({ ...command, lines: [{ case_line_id: goodsLine, intact_quantity: -1 }] })]) expect((await handleReturnExamination(req(body), path)).status).toBe(400);
    expect((await handleReturnExamination(req(" ".repeat(16385)), path)).status).toBe(413); expect(fetchMock).not.toHaveBeenCalled();
    for (const data of [{ ...goodsReceipt, inspected_by: goodsID }, { ...goodsReceipt, private: "secret" }, { ...goodsReceipt, lines: [{ case_line_id: goodsLine, intact_quantity: 0, damaged_quantity: 1, undetermined_quantity: 0 }] }, { ...goodsReceipt, request_id: goodsOwner }]) { fetchMock.mockResolvedValue(Response.json({ data })); expect((await handleReturnExamination(req(JSON.stringify(command)), path)).status).toBe(502); }
    for (const raw of [JSON.stringify({ data: goodsContext }) + "{}", JSON.stringify({ data: goodsContext }).replace('"revision":1', '"revision":1,"revision":1'), " ".repeat(32769)]) { fetchMock.mockResolvedValue(new Response(raw, { headers: { "Content-Type": "application/json" } })); expect((await handleReturnExamination(req(), path)).status).toBe(502); }
    fetchMock.mockResolvedValue(new Response(null, { status: 307, headers: { Location: "https://evil.test" } })); expect((await handleReturnExamination(req(), path)).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json({ secret: "do not disclose" }, { status: 429, headers: { "Retry-After": "3" } })); const result = await handleReturnExamination(req(), path); expect(result.status).toBe(429); expect(result.headers.get("retry-after")).toBe("3"); expect(await result.text()).not.toContain("do not disclose");
  });
  it("uses the actual route dispatch and handles missing sessions, custody conflicts and OIDC cookies safely", async () => {
    vi.mocked(requireEmployeeSession).mockRejectedValueOnce(new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "Missing session"));
    expect((await GET(req(), { params: Promise.resolve({ path }) })).status).toBe(401);
    fetchMock.mockResolvedValue(new Response("private custody details", { status: 409 }));
    const missing = await GET(req(), { params: Promise.resolve({ path }) }); expect(missing.status).toBe(409); expect(await missing.text()).not.toContain("private custody details");
    fetchMock.mockResolvedValue(Response.json({ data: goodsReceipt }, { status: 201 }));
    expect((await POST(req(JSON.stringify(command)), { params: Promise.resolve({ path }) })).status).toBe(201);
    vi.stubEnv("WEB_AUTH_MODE", "oidc");
    const oidc = new NextRequest(url, { headers: { Cookie: "oma_access_token=trusted-cookie-token; OMAMA_SESSION=unrelated", Authorization: "Bearer forged" } });
    fetchMock.mockResolvedValue(Response.json({ data: goodsContext }));
    expect((await GET(oidc, { params: Promise.resolve({ path }) })).status).toBe(200);
    const init = fetchMock.mock.calls.at(-1)![1]; expect(init.headers.get("authorization")).toBe("Bearer trusted-cookie-token"); expect(init.headers.get("cookie")).toBeNull();
  });
  it("exposes actual BFF wire payloads for shared OpenAPI verification", async () => {
    const contexts: unknown[] = [];
    for (const examination of [null, goodsReceipt]) {
      fetchMock.mockResolvedValue(Response.json({ data: { ...goodsContext, examination } }));
      const response = await GET(req(), { params: Promise.resolve({ path }) }); expect(response.status).toBe(200); contexts.push(await response.json());
    }
    fetchMock.mockResolvedValue(Response.json({ data: goodsReceipt }, { status: 201 }));
    const response = await POST(req(JSON.stringify(command)), { params: Promise.resolve({ path }) }); expect(response.status).toBe(201);
    const recorded = await response.json();
    fetchMock.mockResolvedValue(new Response("private provider error", { status: 503 }));
    const error = await GET(req(), { params: Promise.resolve({ path }) }); expect(error.status).toBe(503);
    const wire = { contexts, command: JSON.parse(fetchMock.mock.calls.at(-2)![1].body), recorded, error: await error.json() };
    if (process.env.RETURN_EXAMINATION_CONTRACT_PROBE === "true") console.log("WEB_EXAMINATION_CONTRACT=" + JSON.stringify(wire));
  });
});


