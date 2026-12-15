import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { renderToStaticMarkup } from "react-dom/server";
vi.mock("@/lib/auth/customer-auth", () => ({ withCustomerAuth: (_: unknown, next: (credential?: string) => unknown) => next("5ec62d4a-0108-4da8-a562-a38debe807c5") }));
vi.mock("@/lib/auth/customer-access-server", () => ({ authorizeCustomerCapability: async () => ({ projection: { capabilities: ["SUPPORT_CREATE"] } }), customerAccessFailure: () => ({ status: 503, code: "UNAVAILABLE", message: "Unavailable" }) }));
vi.mock("next/server", async original => ({ ...await original<typeof import("next/server")>(), connection: async () => undefined }));
vi.mock("@/components/layout/site-header", () => ({ SiteHeader: () => null }));
vi.mock("@/components/layout/site-footer", () => ({ SiteFooter: () => null }));
vi.mock("@/features/support/customer-ticket-workspace", () => ({ CustomerTicketWorkspace: () => <div>care-workspace</div> }));
vi.mock("@/app/(storefront)/support/request/support-request-flow", () => ({ SupportRequestFlow: () => <div>legacy-request</div> }));
vi.mock("@/app/(storefront)/support/tickets/[ticketId]/support-ticket-flow", () => ({ SupportTicketFlow: () => <div>legacy-detail</div> }));
import RequestPage from "@/app/(storefront)/support/request/page";
import DetailPage from "@/app/(storefront)/support/tickets/[ticketId]/page";
import ListPage from "@/app/(storefront)/support/tickets/page";
import { handleSupportRequest } from "./support-handler";
import { handleLiveSupport } from "./live-handler";
const fetcher=vi.fn(); const id="5ec62d4a-0108-4da8-a562-a38debe807c5";
describe("Care Ticket is independently opt-in",()=>{
  beforeEach(()=>{
    vi.stubEnv("NODE_ENV","production");vi.stubEnv("CARE_TICKETS_ENABLED","");vi.stubEnv("CUSTOMER_SUPPORT_API_MODE","live");
    vi.stubEnv("CUSTOMER_EXTENSIONS_UPSTREAM_URL","https://legacy.test/api/v1");vi.stubEnv("IDENTITY_UPSTREAM_URL","https://identity.test/api/v1");
    vi.stubEnv("WEB_PUBLIC_URL","https://web.test");vi.stubEnv("WEB_AUTH_MODE","identity-bff");fetcher.mockReset();vi.stubGlobal("fetch",fetcher);
  });
  afterEach(()=>{vi.unstubAllEnvs();vi.unstubAllGlobals();});
  it("preserves legacy UI for absent, false and invalid flags; hides new Care-only list",async()=>{
    for(const flag of ["","false","TRUE","1"]){vi.stubEnv("CARE_TICKETS_ENABLED",flag);
      expect(renderToStaticMarkup(await RequestPage())).toContain("legacy-request");
      expect(renderToStaticMarkup(await DetailPage({params:Promise.resolve({ticketId:id})}))).toContain("legacy-detail");
      await expect(ListPage()).rejects.toThrow();
    } expect(fetcher).not.toHaveBeenCalled();
  });
  it("keeps legacy context/create/detail on the existing upstream in production",async()=>{
    fetcher.mockResolvedValueOnce(Response.json({
      customerMode: "REGISTERED", customer: null, subjects: [], priorities: [],
      linkableOrders: [], servicePromise: "", attachmentPolicy: {},
    }));
    fetcher.mockImplementation(async()=>Response.json({ticketId:id,ticketNumber:"SUP-1",createdAt:new Date().toISOString(),messages:[]}));
    expect((await handleSupportRequest(new NextRequest("https://web.test/api/support/context"),["context"])).status).toBe(200);
    const input={subjectCode:"OTHER",title:"Support request",message:"Please help with my order",requestedPriority:"NORMAL",attachments:[],idempotencyKey:"original-legacy-key-001"};
    expect((await handleSupportRequest(new NextRequest("https://web.test/api/support/tickets",{method:"POST",headers:{origin:"https://web.test","content-type":"application/json"},body:JSON.stringify(input)}),["tickets"])).status).toBe(201);
    expect((await handleSupportRequest(new NextRequest(`https://web.test/api/support/tickets/${id}`),["tickets",id])).status).toBe(200);
    expect(fetcher.mock.calls.map(call=>call[0])).toEqual(["https://legacy.test/api/v1/support/context","https://legacy.test/api/v1/support/tickets",`https://legacy.test/api/v1/support/tickets/${id}`]);
    fetcher.mockClear();expect((await handleLiveSupport(new NextRequest("https://web.test/api/support/tickets"),["tickets"])).status).toBe(404);expect(fetcher).not.toHaveBeenCalled();
  });
  it("uses Care only after explicit opt-in and never falls back after an ambiguous write",async()=>{
    vi.stubEnv("CARE_TICKETS_ENABLED","true");
    expect(renderToStaticMarkup(await RequestPage())).toContain("care-workspace");expect(renderToStaticMarkup(await ListPage())).toContain("care-workspace");
    expect(renderToStaticMarkup(await DetailPage({params:Promise.resolve({ticketId:id})}))).toContain("care-workspace");
    fetcher.mockResolvedValue(Response.json({code:"NOT_FOUND"},{status:404}));
    expect((await handleSupportRequest(new NextRequest("https://web.test/api/support/tickets"),["tickets"])).status).toBe(404);
    expect(fetcher).toHaveBeenCalledTimes(1);expect(fetcher.mock.calls[0][0]).toBe("https://identity.test/api/v1/care-api/tickets");
    fetcher.mockClear();fetcher.mockRejectedValue(new Error("timeout"));
    const request=new NextRequest("https://web.test/api/support/tickets",{method:"POST",headers:{origin:"https://web.test","content-type":"application/json","idempotency-key":"original-care-key-001"},body:JSON.stringify({subject:"Care",category:"OTHER",message:"Help"})});
    expect((await handleSupportRequest(request,["tickets"])).status).toBe(503);expect(fetcher).toHaveBeenCalledTimes(1);expect(fetcher.mock.calls[0][0]).toContain("/care-api/tickets");
  });
  it.each([
    [422, "MEDIA_UNSAFE"],
    [503, "MEDIA_SCAN_UNAVAILABLE"],
  ] as const)("preserves completion status %i and code %s from Identity", async (status, code) => {
    vi.stubEnv("CARE_TICKETS_ENABLED", "true");
    const failure = { code, message: "Unable to process Care request.", requestId: id, errors: [] };
    fetcher.mockResolvedValue(Response.json(failure, { status }));
    const path = ["media", "upload-sessions", id, "complete"];
    const request = new NextRequest(`https://web.test/api/support/${path.join("/")}`, {
      method: "POST",
      headers: { origin: "https://web.test", "content-type": "application/json", "idempotency-key": id },
      body: "{}",
    });
    const response = await handleSupportRequest(request, path);
    expect(response.status).toBe(status);
    expect(await response.json()).toEqual(failure);
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
  it("never enables explicit local mock in production",async()=>{
    vi.stubEnv("CARE_TICKETS_ENABLED","true");vi.stubEnv("CUSTOMER_SUPPORT_API_MODE","mock");
    expect((await handleSupportRequest(new NextRequest("https://web.test/api/support/context"),["context"])).status).toBe(503);expect(fetcher).not.toHaveBeenCalled();
  });
});
