import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.mock("@/features/employee/auth/server", () => ({requireEmployeeSession: vi.fn(), EmployeeAuthorizationError: class extends Error { constructor(readonly status: number, readonly code: string) { super(code); } }}));
import { requireEmployeeSession, EmployeeAuthorizationError } from "@/features/employee/auth/server";
import { handleStaffCareReturns } from "./server";
import { handleStaffInspection } from "./inspection-server";
import { handleStaffCustody } from "./custody-server";
import { handleReturnGoods } from "../return-goods/server";
import { contextFixture as goodsContext, receiptFixture as goodsReceipt, ownerID as goodsOwner, requestID as goodsID, lineID as goodsLine } from "../return-goods/fixture.test-data";
import { returnFixture } from "./fixture";
const id = returnFixture.case_id;
const fetchMock = vi.fn();

describe("dedicated warehouse receiving Web relay", () => {
  const path = ["requests", goodsID, "goods-receipt"], url = `http://localhost:3000/api/admin/return-goods/requests/${goodsID}/goods-receipt`;
  const command = { scope_hash: goodsContext.registration.scope_hash, lines: [{ case_line_id: goodsLine, received_quantity: 1 }], reason: "Counted" };
  const req = (body?: string, suffix = "", origin = "http://localhost:3000") => new NextRequest(url + suffix, { method: body === undefined ? "GET" : "POST", headers: { Cookie: `OMAMA_SESSION=${goodsID}; private=secret`, Authorization: "Bearer forged", "X-User-Id": "forged", Origin: origin, "Content-Type": "application/json", "Idempotency-Key": "return-goods-original-key" }, ...(body === undefined ? {} : { body }) });
  beforeEach(() => {
    vi.clearAllMocks(); vi.stubEnv("ADMIN_RETURN_GOODS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue({ employee: { employeeId: goodsOwner }, permissions: ["RETURN_GOODS_VIEW", "RETURN_GOODS_RECEIVE"] } as never); vi.stubGlobal("fetch", fetchMock);
  });
  afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });
  it("requires dedicated gate, employee, receiving permission, same origin and closed canonical route", async () => {
    vi.stubEnv("ADMIN_RETURN_GOODS_ENABLED", "false"); expect((await handleReturnGoods(req(), path)).status).toBe(404); vi.stubEnv("ADMIN_RETURN_GOODS_ENABLED", "true");
    expect((await handleReturnGoods(req(undefined, "?warehouse_id=forged"), path)).status).toBe(400);
    expect((await handleReturnGoods(req("{}", "", "https://evil.test"), path)).status).toBe(403);
    expect((await handleReturnGoods(req(), [...path, "retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"] } as never); expect((await handleReturnGoods(req(), path)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_GOODS_VIEW"] } as never); expect((await handleReturnGoods(req(JSON.stringify(command)), path)).status).toBe(403);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("preserves original bytes/key and trusted cookie only, validates response and strips cookies", async () => {
    const body = `  ${JSON.stringify(command)}\n`; fetchMock.mockResolvedValue(Response.json({ data: goodsReceipt }, { status: 201, headers: { "Set-Cookie": "secret" } }));
    const result = await handleReturnGoods(req(body), path); expect(result.status).toBe(201); expect(await result.json()).toEqual({ data: goodsReceipt }); expect(result.headers.get("set-cookie")).toBeNull();
    const [target, init] = fetchMock.mock.calls[0]; expect(target).toBe(`http://identity.test/api/v1/admin/return-goods-api/${path.join("/")}`); expect(init.body).toBe(body); expect(init.headers.get("idempotency-key")).toBe("return-goods-original-key"); expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${goodsID}`); expect(init.redirect).toBe("manual");
    for (const name of ["authorization", "x-user-id", "x-internal-token"]) expect(init.headers.get(name)).toBeNull();
    fetchMock.mockResolvedValue(Response.json({ data: goodsContext })); expect((await handleReturnGoods(req(), path)).status).toBe(200);
  });
  it("rejects forged/duplicate/oversized commands and foreign/private/malformed receipts", async () => {
    for (const body of ["{}", JSON.stringify(command).replace('"reason":"Counted"', '"reason":"Counted","reason":"Changed"'), JSON.stringify({ ...command, warehouse_id: goodsID }), JSON.stringify({ ...command, lines: [{ case_line_id: goodsLine, received_quantity: -1 }] })]) expect((await handleReturnGoods(req(body), path)).status).toBe(400);
    expect((await handleReturnGoods(req(" ".repeat(16385)), path)).status).toBe(413); expect(fetchMock).not.toHaveBeenCalled();
    for (const data of [{ ...goodsReceipt, received_by: goodsID }, { ...goodsReceipt, private: "secret" }, { ...goodsReceipt, lines: [{ case_line_id: goodsLine, received_quantity: 2 }] }, { ...goodsReceipt, request_id: goodsOwner }]) { fetchMock.mockResolvedValue(Response.json({ data })); expect((await handleReturnGoods(req(JSON.stringify(command)), path)).status).toBe(502); }
    for (const raw of [JSON.stringify({ data: goodsContext }) + "{}", JSON.stringify({ data: goodsContext }).replace('"revision":1', '"revision":1,"revision":1'), " ".repeat(32769)]) { fetchMock.mockResolvedValue(new Response(raw, { headers: { "Content-Type": "application/json" } })); expect((await handleReturnGoods(req(), path)).status).toBe(502); }
    fetchMock.mockResolvedValue(new Response(null, { status: 307, headers: { Location: "https://evil.test" } })); expect((await handleReturnGoods(req(), path)).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json({ secret: "do not disclose" }, { status: 429, headers: { "Retry-After": "3" } })); const result = await handleReturnGoods(req(), path); expect(result.status).toBe(429); expect(result.headers.get("retry-after")).toBe("3"); expect(await result.text()).not.toContain("do not disclose");
  });
});

describe("custody read Web boundary",()=>{
  const key="11111111-1111-4111-8111-111111111111",path=["cases",key,"custody"],url=`http://localhost:3000/api/admin/care-returns/${path.join("/")}`;
  const value={data:{contract_version:"inventory-return-custody.v1",registration:{contract_version:"inventory-return-inspection-receipt.v1",request_id:key,case_id:key,decision_id:key,decision_version:1,order_id:key,reverse_shipment_id:key,scope_hash:"a".repeat(64),status:"REQUESTED",revision:1,created_at:"2026-01-01T00:00:00Z"},receipt:null}};
  const fetcher=vi.fn();
  const req=(suffix="",method="GET")=>new NextRequest(url+suffix,{method,headers:{Cookie:`OMAMA_SESSION=${key}; private=secret`,Authorization:"Bearer forged","X-User-Id":"spoof","Idempotency-Key":"unused-original-key"},...(method==="POST"?{body:"{}"}:{})});
  beforeEach(()=>{vi.clearAllMocks();vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED","true");vi.stubEnv("ADMIN_CARE_CUSTODY_READ_ENABLED","true");vi.stubEnv("WEB_AUTH_MODE","identity-bff");vi.stubEnv("WEB_PUBLIC_URL","http://localhost:3000");vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP","true");vi.stubEnv("IDENTITY_UPSTREAM_URL","http://identity.test/api/v1");vi.mocked(requireEmployeeSession).mockResolvedValue({permissions:["RETURN_CASE_VIEW"]} as never);vi.stubGlobal("fetch",fetcher);});
  afterEach(()=>{vi.unstubAllGlobals();vi.unstubAllEnvs();});
  it("gates strictly and never accepts queries, writes or insufficient permissions",async()=>{
    for(const flag of ["ADMIN_CARE_RETURNS_ENABLED","ADMIN_CARE_CUSTODY_READ_ENABLED"]){vi.stubEnv(flag,"false");expect((await handleStaffCareReturns(req(),path)).status).toBe(404);vi.stubEnv(flag,"true");}
    expect((await handleStaffCareReturns(req("?warehouse_id=spoof"),path)).status).toBe(400);
    expect((await handleStaffCareReturns(req("","POST"),path)).status).toBe(404);
    expect((await handleStaffCustody(req(),[...path,"retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions:[]} as never);expect((await handleStaffCareReturns(req(),path)).status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards only trusted session credentials and a bounded validated read",async()=>{
    fetcher.mockResolvedValue(Response.json(value,{headers:{"Set-Cookie":"private"}}));
    const response=await handleStaffCareReturns(req(),path);expect(response.status).toBe(200);expect(await response.json()).toEqual(value);expect(response.headers.get("set-cookie")).toBeNull();expect(response.headers.get("cache-control")).toBe("no-store");
    expect(fetcher).toHaveBeenCalledTimes(1);const [target,init]=fetcher.mock.calls[0];expect(target).toBe(`http://identity.test/api/v1/admin/care-returns-api/${path.join("/")}`);expect(init.method).toBe("GET");expect(init.body).toBeUndefined();expect(init.redirect).toBe("manual");expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${key}`);
    for(const h of ["authorization","x-user-id","idempotency-key"])expect(init.headers.get(h)).toBeNull();
  });
  it("fails closed on foreign/private/duplicate/large payloads and redacts upstream errors",async()=>{
    for(const bad of [{...value,private:"secret"},{data:{...value.data,received_by:"private"}},{data:{...value.data,registration:{...value.data.registration,case_id:"22222222-2222-4222-8222-222222222222"}}}]){fetcher.mockResolvedValue(Response.json(bad));expect((await handleStaffCareReturns(req(),path)).status).toBe(502);}
    for(const raw of [JSON.stringify(value)+"{}",JSON.stringify(value).replace('"revision":1','"revision":1,"revision":1')," ".repeat(16385)]){fetcher.mockResolvedValue(new Response(raw,{headers:{"Content-Type":"application/json"}}));expect((await handleStaffCareReturns(req(),path)).status).toBe(502);}
    for(const status of [201,202,307]){fetcher.mockResolvedValue(new Response(JSON.stringify(value),{status,headers:{"Content-Type":"application/json"}}));expect((await handleStaffCareReturns(req(),path)).status).toBe(502);}
    for(const status of [401,403,404,409,429,503]){fetcher.mockResolvedValue(Response.json({message:"private"},{status,headers:{"Retry-After":"3"}}));const response=await handleStaffCareReturns(req(),path);expect(response.status).toBe(status);expect(await response.text()).not.toContain("private");expect(response.headers.get("retry-after")).toBe("3");}
    vi.mocked(requireEmployeeSession).mockRejectedValue(new EmployeeAuthorizationError(401,"AUTH_REQUIRED","private"));expect((await handleStaffCareReturns(req(),path)).status).toBe(401);
  });
});
function request(body?: unknown, origin = "http://localhost:3000", key = "care-return-review-0001") {
  return new NextRequest(`http://localhost:3000/api/admin/care-returns/cases${body ? `/${id}/actions` : ""}`, {method: body ? "POST" : "GET", headers: {origin, "content-type": "application/json", "idempotency-key": key, cookie: "OMAMA_SESSION=11111111-1111-4111-8111-111111111111; private=do-not-forward", Authorization: "Bearer forged", "X-User-Id": "forged", "X-Internal-Token": "forged"}, ...(body ? {body: JSON.stringify(body)} : {})});
}
const review = {action: "START_REVIEW", expected_revision: 1, note: "Review evidence"};
const paths = ["cases", id, "actions"];
describe("native staff Return BFF", () => {
  const pickupPath = ["cases", id, "pickup-recovery"];
  const pickup = { data: { case_id: id, decision_id: id, status: "PENDING", revision: 4, attempts: 0, next_attempt_at: "2026-12-03T00:00:00Z" } };
  it("gates pickup independently and requires global decision authority and same-origin mutation", async () => {
    expect((await handleStaffCareReturns(request(), pickupPath)).status).toBe(404);
    vi.stubEnv("ADMIN_CARE_PICKUP_RECOVERY_ENABLED", "true");
    expect((await handleStaffCareReturns(request(), [...pickupPath, "retry"])).status).toBe(404);
    expect((await handleStaffCareReturns(request({ reason: "Checked", expected_revision: 3 }), pickupPath)).status).toBe(404);
    expect((await handleStaffCareReturns(request({ reason: "Checked", expected_revision: 3 }, "https://evil.test"), [...pickupPath, "retry"])).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"] } as never);
    expect((await handleStaffCareReturns(request({ reason: "Checked", expected_revision: 3 }), [...pickupPath, "retry"])).status).toBe(403);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("preserves pickup command identity and strips forged headers on the session relay", async () => {
    vi.stubEnv("ADMIN_CARE_PICKUP_RECOVERY_ENABLED", "true");
    const body = { reason: "Shipping checked", expected_revision: 3 };
    fetchMock.mockResolvedValue(Response.json(pickup, { status: 202, headers: { "Set-Cookie": "private", "Retry-After": "2" } }));
    const response = await handleStaffCareReturns(request(body), [...pickupPath, "retry"]);
    expect(response.status).toBe(202); expect(await response.json()).toEqual(pickup); expect(response.headers.get("set-cookie")).toBeNull(); expect(response.headers.get("retry-after")).toBe("2");
    const [url, init] = fetchMock.mock.calls[0]; expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/pickup-recovery/retry`);
    expect(init.body).toBe(JSON.stringify(body)); expect(init.headers.get("idempotency-key")).toBe("care-return-review-0001");
    expect(init.headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111");
    for (const name of ["authorization", "x-internal-token", "x-user-id"]) expect(init.headers.get(name)).toBeNull();
    expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
  });
  it("rejects malformed pickup commands and unsafe or status-mismatched receipts", async () => {
    vi.stubEnv("ADMIN_CARE_PICKUP_RECOVERY_ENABLED", "true");
    for (const body of [{ reason: "Checked" }, { reason: "Checked", expected_revision: 2147483647 }, { reason: "Checked", expected_revision: 3, actor_id: id }]) expect((await handleStaffCareReturns(request(body), [...pickupPath, "retry"])).status).toBe(400);
    expect(fetchMock).not.toHaveBeenCalled();
    const duplicate = request({ reason: "a", expected_revision: 3 });
    const raw = new NextRequest(duplicate.url, { method: "POST", headers: duplicate.headers, body: '{"reason":"a","reason":"b","expected_revision":3}' });
    expect((await handleStaffCareReturns(raw, [...pickupPath, "retry"])).status).toBe(400);
    for (const payload of [{ ...pickup, reason: "private" }, { data: { ...pickup.data, lease_id: "private" } }, { data: { ...pickup.data, case_id: "wrong" } }, { data: { ...pickup.data, decision_id: "wrong" } }]) {
      fetchMock.mockResolvedValue(Response.json(payload)); const response = await handleStaffCareReturns(request(), pickupPath); expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    fetchMock.mockResolvedValue(new Response(JSON.stringify(pickup).replace('"revision":4', '"revision":4,"revision":5'), { headers: { "content-type": "application/json" } }));
    expect((await handleStaffCareReturns(request(), pickupPath)).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json(pickup, { status: 200 }));
    expect((await handleStaffCareReturns(request({ reason: "Checked", expected_revision: 3 }), [...pickupPath, "retry"])).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json({ data: { ...pickup.data, status: "CONFIRMED", confirmed_at: pickup.data.next_attempt_at } }, { status: 200 }));
    expect((await handleStaffCareReturns(request({ reason: "Checked", expected_revision: 3 }), [...pickupPath, "retry"])).status).toBe(200);
  });
  const intakePath = ["intakes", id, "cancellation"];
  const intakeSnapshot = { data: { case_id: id, status: "PENDING", revision: 1, attempts: 0, next_attempt_at: "2026-12-03T00:00:00Z" } };
  it("gates intake separately and requires exact route, origin and review permission", async () => {
    expect((await handleStaffCareReturns(request(), intakePath)).status).toBe(404);
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    expect((await handleStaffCareReturns(request({ reason: "Checked" }, "https://evil.test"), intakePath)).status).toBe(403);
    expect((await handleStaffCareReturns(request(), [...intakePath, "retry"])).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW"] } as never);
    expect((await handleStaffCareReturns(request({ reason: "Checked" }), intakePath)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("relays intake retry with the exact body/key and only trusted session headers", async () => {
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    const body = { reason: "Provider fixed", expected_revision: 3 };
    fetchMock.mockResolvedValue(Response.json(intakeSnapshot, { status: 202, headers: { "Set-Cookie": "private" } }));
    const response = await handleStaffCareReturns(request(body), [...intakePath, "retry"]);
    expect(response.status).toBe(202); expect(await response.json()).toEqual(intakeSnapshot);
    expect(response.headers.get("set-cookie")).toBeNull(); expect(response.headers.get("cache-control")).toBe("no-store");
    const [url, init] = fetchMock.mock.calls[0]; expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/intakes/${id}/cancellation/retry`);
    expect(init.body).toBe(JSON.stringify(body)); expect(init.headers.get("idempotency-key")).toBe("care-return-review-0001");
    expect(init.headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111");
    for (const name of ["authorization", "x-internal-token", "x-user-id"]) expect(init.headers.get(name)).toBeNull();
    expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
  });
  it("rejects intake command overrides, wrong receipts and dependency uncertainty", async () => {
    vi.stubEnv("ADMIN_CARE_INTAKE_CANCELLATIONS_ENABLED", "true");
    for (const body of [{ reason: "Checked", order_id: id }, { reason: " " }, { reason: "Checked", expected_revision: 1 }]) expect((await handleStaffCareReturns(request(body), intakePath)).status).toBe(400);
    expect((await handleStaffCareReturns(request({ reason: "Fixed" }), [...intakePath, "retry"])).status).toBe(400); expect(fetchMock).not.toHaveBeenCalled();
    for (const payload of [{ ...intakeSnapshot, reason: "private" }, { data: { ...intakeSnapshot.data, reason: "private" } }, { data: { ...intakeSnapshot.data, case_id: "wrong" } }, { data: { ...intakeSnapshot.data, status: "CONFIRMED" } }]) {
      fetchMock.mockResolvedValue(Response.json(payload)); const response = await handleStaffCareReturns(request(), intakePath);
      expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    fetchMock.mockResolvedValue(Response.json(intakeSnapshot, { status: 200 })); expect((await handleStaffCareReturns(request({ reason: "Checked" }), intakePath)).status).toBe(502);
    for (const status of [401, 403, 404, 409, 429, 503]) {
      fetchMock.mockResolvedValue(Response.json({ code: "CARE_UPSTREAM_ERROR", message: "private" }, { status, headers: { "Retry-After": "2" } }));
      const response = await handleStaffCareReturns(request(), intakePath); expect(response.status).toBe(status); expect(response.headers.get("retry-after")).toBe("2"); expect(await response.text()).not.toContain("private");
    }
  });
  it("relays exact read-only shipment routes with trusted credentials and no query overrides", async () => {
    const path = ["cases", id, "reverse-shipment"];
    const snapshot = { data: { return_shipment_id: id, status: "CREATED", revision: 2 } };
    fetchMock.mockResolvedValue(Response.json(snapshot, { headers: { "Set-Cookie": "private" } }));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(200); expect(await response.json()).toEqual(snapshot);
    expect(response.headers.get("cache-control")).toBe("no-store"); expect(response.headers.get("set-cookie")).toBeNull();
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/reverse-shipment`);
    expect(init.method).toBe("GET"); expect(init.body).toBeUndefined(); expect(init.redirect).toBe("manual");
    expect(init.headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111");
    for (const name of ["authorization", "x-user-id", "x-internal-token", "idempotency-key"]) expect(init.headers.get(name)).toBeNull();
    fetchMock.mockClear();
    expect((await handleStaffCareReturns(new NextRequest(`http://localhost/api/admin/care-returns/cases/${id}/reverse-shipment?shipment_id=${id}`), path)).status).toBe(400);
    expect((await handleStaffCareReturns(request(review), path)).status).toBe(404);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_DECIDE"] } as never);
    expect((await handleStaffCareReturns(request(), path)).status).toBe(403);
    expect(fetchMock).not.toHaveBeenCalled();
  });
  it("does not relay private or malformed shipment data and preserves dependency failure", async () => {
    const path = ["cases", id, "reverse-shipment"];
    const valid = { data: { return_shipment_id: id, status: "CREATED", revision: 1 } };
    for (const payload of [{ data: null }, valid]) {
      fetchMock.mockResolvedValue(Response.json(payload));
      const response = await handleStaffCareReturns(request(), path);
      expect(response.status).toBe(200); expect(await response.json()).toEqual(payload);
    }
    for (const payload of [{}, { ...valid, phone: "private" }, { data: { ...valid.data, address: "private" } }, { data: { ...valid.data, status: "DELIVERED" } }, { data: { ...valid.data, revision: Number.MAX_SAFE_INTEGER + 1 } }]) {
      fetchMock.mockResolvedValue(Response.json(payload));
      const response = await handleStaffCareReturns(request(), path);
      expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    fetchMock.mockResolvedValue(Response.json(valid, { status: 201 }));
    expect((await handleStaffCareReturns(request(), path)).status).toBe(502);
    fetchMock.mockResolvedValue(Response.json({ code: "DEPENDENCY_UNAVAILABLE", message: "private" }, { status: 503 }));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(503); expect(await response.text()).not.toContain("private");
  });
  it("requires separate evidence permission and forwards only the case/file route", async () => {
    const path = ["cases", id, "evidence", returnFixture.lines[0].case_line_id, "access"];
    expect((await handleStaffCareReturns(request(), path)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_EVIDENCE_VIEW"]} as never);
    fetchMock.mockResolvedValue(Response.json({data: {file_id: path[3], access_url: "https://storage.test/private"}}));
    const response = await handleStaffCareReturns(request(), path);
    expect(response.status).toBe(200); expect(response.headers.get("cache-control")).toBe("no-store");
    expect(fetchMock.mock.calls[0][0]).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/evidence/${path[3]}/access`);
    const withOwner = new NextRequest(`http://localhost/api/admin/care-returns/cases/${id}/evidence/${path[3]}/access?owner_id=forged`);
    expect((await handleStaffCareReturns(withOwner, path)).status).toBe(400);
  });
  beforeEach(() => {
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true"); vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
    fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock); vi.mocked(requireEmployeeSession).mockReset();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW", "RETURN_CASE_DECIDE"]} as never);
  });
  afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
  it("defaults off independently and rejects unknown routes", async () => {
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "false"); expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(404); expect(requireEmployeeSession).not.toHaveBeenCalled();
    vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true");
    for (const path of [["refunds"], ["cases", id, "files"], ["cases", ".."], ["cases", id, "../refund"]]) expect((await handleStaffCareReturns(request(), path)).status).toBe(404);
    expect((await handleStaffCareReturns(request(review), ["cases"])).status).toBe(404); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("rejects cross-origin requests, duplicate queries and spoofed filters", async () => {
    expect((await handleStaffCareReturns(request(review, "https://evil.test"), paths)).status).toBe(403);
    for (const query of ["page=1&page=2", "pageSize=101", "status=REFUNDED", "customer_id=forged"]) {
      expect((await handleStaffCareReturns(new NextRequest(`http://localhost/api/admin/care-returns/cases?${query}`), ["cases"])).status).toBe(400);
    }
    expect(requireEmployeeSession).not.toHaveBeenCalled(); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("requires view, action and separate positive-waiver permissions", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW"]} as never);
    expect((await handleStaffCareReturns(request(review), paths)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_DECIDE"]} as never);
    const decision = {action: "DECIDE", expected_revision: 2, note: "Reviewed", reason_code: "DAMAGED", return_required: false, lines: [{return_case_line_id: returnFixture.lines[0].case_line_id, approved_quantity: 1, approved_amount_minor: 100}]};
    expect((await handleStaffCareReturns(request(decision), paths)).status).toBe(403); expect(fetchMock).not.toHaveBeenCalled();
    vi.mocked(requireEmployeeSession).mockResolvedValue({permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_DECIDE", "RETURN_CASE_REFUND_WITHOUT_RETURN"]} as never);
    fetchMock.mockResolvedValue(Response.json(returnFixture));
    expect((await handleStaffCareReturns(request(decision), paths)).status).toBe(200);
  });
  it("forwards only trusted credentials, exact body and retry key", async () => {
    fetchMock.mockResolvedValue(Response.json(returnFixture, {headers: {"Set-Cookie": "private"}}));
    const response = await handleStaffCareReturns(request(review), paths);
    expect(response.status).toBe(200); expect(response.headers.get("cache-control")).toBe("no-store"); expect(response.headers.get("set-cookie")).toBeNull();
    const [url, init] = fetchMock.mock.calls[0]; const headers = init.headers as Headers;
    expect(url).toBe(`http://identity.test/api/v1/admin/care-returns-api/cases/${id}/actions`);
    expect(headers.get("cookie")).toBe("OMAMA_SESSION=11111111-1111-4111-8111-111111111111"); expect(headers.get("origin")).toBe("http://localhost:3000");
    for (const name of ["authorization", "x-user-id", "x-internal-token"]) expect(headers.get(name)).toBeNull();
    expect(headers.get("idempotency-key")).toBe("care-return-review-0001"); expect(init.body).toBe(JSON.stringify(review)); expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
  });
  it("supports the existing OIDC access-token cookie without trusting browser bearer", async () => {
    vi.stubEnv("WEB_AUTH_MODE", "oidc"); fetchMock.mockResolvedValue(Response.json({items: [], total: 0}));
    const req = new NextRequest("http://localhost:3000/api/admin/care-returns/cases", {headers: {cookie: "oma_access_token=trusted-token", Authorization: "Bearer forged"}});
    expect((await handleStaffCareReturns(req, ["cases"])).status).toBe(200);
    expect(fetchMock.mock.calls[0][1].headers.get("authorization")).toBe("Bearer trusted-token"); expect(fetchMock.mock.calls[0][1].headers.get("cookie")).toBeNull();
  });
  it("requires keys, valid bounded JSON and exact fields", async () => {
    expect((await handleStaffCareReturns(request(review, undefined, ""), paths)).status).toBe(400);
    expect((await handleStaffCareReturns(request({...review, actor_id: "forged"}), paths)).status).toBe(400);
    expect((await handleStaffCareReturns(request({...review, note: "x".repeat(70000)}), paths)).status).toBe(413); expect(fetchMock).not.toHaveBeenCalled();
  });
  it("redacts upstream errors and preserves Retry-After for identical retries", async () => {
    fetchMock.mockResolvedValue(Response.json({code: "REVISION_CONFLICT", message: "private database info"}, {status: 409, headers: {"Retry-After": "2"}}));
    const response = await handleStaffCareReturns(request(review), paths);
    expect(response.status).toBe(409); expect(response.headers.get("retry-after")).toBe("2"); expect(await response.text()).not.toContain("private database info");
  });
  it("fails closed on redirects, non-JSON, oversized replies and authentication errors", async () => {
    for (const reply of [new Response(null, {status: 302}), new Response("<html>private</html>"), new Response("x".repeat((1 << 20) + 1), {headers: {"Content-Type": "application/json"}})]) { fetchMock.mockResolvedValue(reply); expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(502); }
    vi.mocked(requireEmployeeSession).mockRejectedValue(new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "Expired"));
    expect((await handleStaffCareReturns(request(), ["cases"])).status).toBe(401);
  });
});

describe("inspection registration Web boundary", () => {
const id = "11111111-1111-4111-8111-111111111111"; const decision = "22222222-2222-4222-8222-222222222222";
const path = ["cases", id, "inspection-request"]; const url = `http://localhost:3000/api/admin/care-returns/${path.join("/")}`;
const command = ` { "decision_id": "${decision}" } `;
const receipt = { data: { contract_version: "inventory-return-inspection-receipt.v1", request_id: id, case_id: id, decision_id: decision, decision_version: 1, order_id: id, reverse_shipment_id: id, scope_hash: "a".repeat(64), status: "REQUESTED", revision: 1, created_at: "2026-01-01T00:00:00Z" } };
const fetcher = vi.fn();
function request(body?: string, suffix = "") {
  return new NextRequest(url + suffix, { method: body === undefined ? "GET" : "POST", headers: { Origin: "http://localhost:3000", "Content-Type": "application/json", "Idempotency-Key": "inspection-original-key-001", Cookie: `OMAMA_SESSION=${id}; private=secret`, Authorization: "Bearer forged", "X-User-Id": "spoof", "X-Internal-Token": "spoof" }, ...(body === undefined ? {} : { body }) });
}
beforeEach(() => {
  vi.clearAllMocks(); vi.stubEnv("ADMIN_CARE_RETURNS_ENABLED", "true"); vi.stubEnv("ADMIN_CARE_INSPECTION_REQUESTS_ENABLED", "true");
  vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1");
  vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true");
  vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW", "RETURN_CASE_REVIEW"] } as never); vi.stubGlobal("fetch", fetcher);
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });
describe("requests", () => {
  it("requires independent parent/child gates, exact route and supported methods", async () => {
    for (const flag of ["ADMIN_CARE_RETURNS_ENABLED", "ADMIN_CARE_INSPECTION_REQUESTS_ENABLED"]) {
      vi.stubEnv(flag, "false"); expect((await handleStaffCareReturns(request(), path)).status).toBe(404); vi.stubEnv(flag, "true");
    }
    expect((await handleStaffInspection(request(), [...path, "retry"])).status).toBe(404);
    expect((await handleStaffInspection(new NextRequest(url, { method: "PATCH" }), path)).status).toBe(404);
    for (const suffix of ["?actor_id=spoof", "?page=1"]) expect((await handleStaffInspection(request(undefined, suffix), path)).status).toBe(400);
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("denies untrusted Origin, missing sessions and insufficient permissions before relay", async () => {
    const foreign = request(command); foreign.headers.set("origin", "https://evil.test");
    expect((await handleStaffCareReturns(foreign, path)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockResolvedValue({ permissions: ["RETURN_CASE_VIEW"] } as never);
    expect((await handleStaffCareReturns(request(command), path)).status).toBe(403);
    vi.mocked(requireEmployeeSession).mockRejectedValue(new EmployeeAuthorizationError(401, "AUTH_REQUIRED", "private"));
    const response = await handleStaffCareReturns(request(), path); expect(response.status).toBe(401); expect(await response.text()).not.toContain("private");
    expect(fetcher).not.toHaveBeenCalled();
  });
  it("forwards original bytes/key and only trusted session credentials exactly once", async () => {
    fetcher.mockResolvedValue(Response.json(receipt, { status: 201, headers: { "Set-Cookie": "private", "Retry-After": "2" } }));
    const response = await handleStaffCareReturns(request(command), path);
    expect(response.status).toBe(201); expect(await response.json()).toEqual(receipt); expect(response.headers.get("set-cookie")).toBeNull();
    expect(response.headers.get("retry-after")).toBe("2"); expect(response.headers.get("cache-control")).toBe("no-store");
    expect(fetcher).toHaveBeenCalledTimes(1); const [target, init] = fetcher.mock.calls[0];
    expect(target).toBe(`http://identity.test/api/v1/admin/care-returns-api/${path.join("/")}`); expect(init.body).toBe(command);
    expect(init.headers.get("idempotency-key")).toBe("inspection-original-key-001"); expect(init.headers.get("cookie")).toBe(`OMAMA_SESSION=${id}`);
    for (const name of ["authorization", "x-user-id", "x-internal-token"]) expect(init.headers.get(name)).toBeNull();
    expect(init.headers.get("origin")).toBe("http://localhost:3000"); expect(init.redirect).toBe("manual"); expect(init.cache).toBe("no-store");
    fetcher.mockResolvedValue(Response.json(receipt)); expect((await handleStaffCareReturns(request(), path)).status).toBe(200);
  });
  it("rejects duplicates, caller scope, trailing JSON, bad media, oversized and malformed UTF-8", async () => {
    for (const body of ["{}", "null", command + "{}", command.replace("decision_id", "actor_id"), command.replace(" }", ', "lines":[] }'), command.replace(" }", `, "decision_id":"${decision}" }`), command.replace("decision_id", "decision_ID")]) expect((await handleStaffCareReturns(request(body), path)).status).toBe(400);
    const duplicate = request(command); duplicate.headers.append("Idempotency-Key", "second-original-key-001"); expect((await handleStaffCareReturns(duplicate, path)).status).toBe(400);
    const media = request(command); media.headers.append("Content-Type", "application/json"); expect((await handleStaffCareReturns(media, path)).status).toBe(415);
    expect((await handleStaffCareReturns(request(" ".repeat(2049)), path)).status).toBe(413);
    const invalid = request(command); const raw = new NextRequest(url, { method: "POST", headers: invalid.headers, body: new Uint8Array([0xff, 0xfe]) });
    expect((await handleStaffCareReturns(raw, path)).status).toBe(400); expect(fetcher).not.toHaveBeenCalled();
  });
  it("fails closed on unbound/private/duplicate/oversized receipts and invalid success status", async () => {
    for (const value of [{ ...receipt, private: "secret" }, { data: { ...receipt.data, address: "private" } }, { data: { ...receipt.data, case_id: decision } }, { data: { ...receipt.data, decision_id: id } }, { data: { ...receipt.data, status: "INSPECTED" } }]) {
      fetcher.mockResolvedValue(Response.json(value)); const response = await handleStaffCareReturns(request(command), path);
      expect(response.status).toBe(502); expect(await response.text()).not.toContain("private");
    }
    for (const text of [JSON.stringify(receipt).replace('"revision":1', '"revision":1,"revision":1'), JSON.stringify(receipt) + "{}", " ".repeat(8193)]) {
      fetcher.mockResolvedValue(new Response(text, { headers: { "Content-Type": "application/json" } })); expect((await handleStaffCareReturns(request(), path)).status).toBe(502);
    }
    fetcher.mockResolvedValue(Response.json(receipt, { status: 201 })); expect((await handleStaffCareReturns(request(), path)).status).toBe(502);
    fetcher.mockResolvedValue(Response.json(receipt, { status: 202 })); expect((await handleStaffCareReturns(request(command), path)).status).toBe(502);
  });
  it("redacts errors, refuses redirects and never retries an uncertain mutation", async () => {
    for (const code of [401, 403, 404, 409, 429, 503]) {
      fetcher.mockResolvedValue(Response.json({ code: "DEPENDENCY_UNAVAILABLE", message: "private details" }, { status: code, headers: { "Retry-After": "5" } }));
      const count = fetcher.mock.calls.length; const response = await handleStaffCareReturns(request(command), path);
      expect(response.status).toBe(code); expect(fetcher.mock.calls).toHaveLength(count + 1); expect(await response.text()).not.toContain("private details"); expect(response.headers.get("retry-after")).toBe("5");
    }
    fetcher.mockResolvedValue(new Response(null, { status: 302, headers: { Location: "https://trap.test" } })); expect((await handleStaffCareReturns(request(command), path)).status).toBe(502);
    fetcher.mockRejectedValue(new Error("private network error")); const response = await handleStaffCareReturns(request(command), path); expect(response.status).toBe(503); expect(await response.text()).not.toContain("private network");
  });
});
});
