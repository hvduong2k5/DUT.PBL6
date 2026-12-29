import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
vi.mock("@/lib/auth/customer-auth", () => ({ withCustomerAuth: (_: unknown, next: (credential?: string) => unknown) => next("5ec62d4a-0108-4da8-a562-a38debe807c5") }));
import { handleLiveSupport } from "./live-handler";
import { handleCareReturns } from "@/app/api/care-returns/handler";
const upstream = vi.fn(); const id = "5ec62d4a-0108-4da8-a562-a38debe807c5";
function request(origin = "http://localhost:3000", body: object = { subject: "Test", category: "OTHER", message: "Help" }) { return new NextRequest("http://localhost:3000/api/support/tickets", { method: "POST", headers: { origin, "content-type": "application/json", "idempotency-key": "repeatable-key-123456", "x-user-id": "forged" }, body: JSON.stringify(body) }); }
describe("registered customer Care boundary", () => {
 it("extends only complete relay budgets for both Ticket and Return", async () => {
  const budget=vi.spyOn(AbortSignal,"timeout");
  try {
   upstream.mockImplementation(async()=>Response.json({data:{file_id:id,status:"READY",scan_status:"CLEAN"}}));
   expect((await handleLiveSupport(request(undefined,{}),["media","upload-sessions",id,"complete"])).status).toBe(200);
   expect(budget).toHaveBeenLastCalledWith(180000);
   vi.stubEnv("CARE_RETURNS_ENABLED","true");
   expect((await handleCareReturns(request(undefined,{}),["media","upload-sessions",id,"complete"])).status).toBe(200);
   expect(budget).toHaveBeenLastCalledWith(180000);
   expect((await handleLiveSupport(request(),["tickets"])).status).toBe(200);
   expect(budget).toHaveBeenLastCalledWith(12000);
  } finally {budget.mockRestore();}
 });
 beforeEach(() => { vi.stubEnv("CARE_TICKETS_ENABLED", "true"); vi.stubEnv("CUSTOMER_SUPPORT_API_MODE", "live"); });
 afterEach(() => { vi.unstubAllEnvs(); vi.unstubAllGlobals(); });
 beforeEach(() => { vi.stubEnv("WEB_AUTH_MODE", "identity-bff"); vi.stubEnv("WEB_PUBLIC_URL", "http://localhost:3000"); vi.stubEnv("WEB_OIDC_ALLOW_LOCAL_HTTP", "true"); vi.stubEnv("IDENTITY_UPSTREAM_URL", "http://identity.test/api/v1"); upstream.mockReset(); vi.stubGlobal("fetch", upstream); });
 it("blocks cross-site writes, private routes and wrong media purpose", async () => {
  expect((await handleLiveSupport(request("https://evil.test"),["tickets"])).status).toBe(403);
  expect((await handleLiveSupport(request(),["admin","support","tickets"])).status).toBe(404);
  expect((await handleLiveSupport(request(undefined,{purpose:"RETURN_EVIDENCE"}),["media","upload-sessions"])).status).toBe(400); expect(upstream).not.toHaveBeenCalled();
 });
 it("retains native verified file refs and only trusted cookie credentials", async () => {
  upstream.mockResolvedValue(Response.json({data:{id}}, {status:201}));
  const response=await handleLiveSupport(request(undefined,{subject:"Test",category:"OTHER",message:"Help",file_ids:[id]}),["tickets"]);
  expect(response.status).toBe(201); const [url,init]=upstream.mock.calls[0]; expect(url).toBe("http://identity.test/api/v1/care-api/tickets"); expect(init.headers.get("x-user-id")).toBeNull(); expect(init.headers.get("cookie")).toContain("OMAMA_SESSION="); expect(JSON.parse(init.body).file_ids).toEqual([id]); expect(init.headers.get("idempotency-key")).toBe("repeatable-key-123456");
 });
 it("preserves ownership denial and fails closed on redirects/outage", async () => {
  upstream.mockResolvedValue(Response.json({code:"NOT_FOUND",message:"Not found",requestId:"test"},{status:404})); expect((await handleLiveSupport(request(),["tickets",id,"messages"])).status).toBe(404);
  upstream.mockResolvedValue(new Response(null,{status:302})); expect((await handleLiveSupport(request(),["tickets"])).status).toBe(502);
  upstream.mockRejectedValue(new Error("offline")); expect((await handleLiveSupport(request(),["tickets"])).status).toBe(503);
 });
});
