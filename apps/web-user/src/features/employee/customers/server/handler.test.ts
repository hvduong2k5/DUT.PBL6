import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { handleCustomers, parseCustomerQuery, parseCustomerRoute } from "./handler";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn()
}));

const CUSTOMER_ID = "00000000-0000-4000-8000-000000000002";
const ROW = {
  id: CUSTOMER_ID, user_id: "00000000-0000-4000-8000-000000000003",
  full_name: "Nguyen Van A", phone_number: "0905000000", email: "a@example.test",
  gender: "MALE", status: "ACTIVE",
  created_at: "2026-12-01T00:00:00Z", updated_at: "2026-12-02T00:00:00Z",
  date_of_birth: "1990-01-02", preferences: { allergy_alert: ["PEANUT"] }
};

function session(permissions: string[], grants?: unknown) {
  return {
    permissions,
    ...(grants ? { permissionGrants: grants } : {}),
    scopes: []
  } as unknown as EmployeeSession;
}

function request(path = "", method = "GET") {
  return new NextRequest(`https://store.test/api/admin/customers${path}`, {
    method,
    headers: { Cookie: "oma_access_token=staff-token" }
  });
}

describe("Customers BFF handler", () => {
  beforeEach(() => {
    vi.stubEnv("API_GATEWAY_UPSTREAM_URL", "https://gateway.test/api/v1");
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["CUSTOMER_PROFILE_VIEW"],
      [{ permissionCode: "CUSTOMER_PROFILE_VIEW", scopeType: "GLOBAL", scopeId: null }]
    ));
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("allowlists read routes only", () => {
    expect(parseCustomerRoute("GET", [])).toEqual({ kind: "list" });
    expect(parseCustomerRoute("GET", [CUSTOMER_ID])).toEqual({ kind: "detail", customerId: CUSTOMER_ID });
    expect(parseCustomerRoute("POST", [])).toBeUndefined();
    expect(parseCustomerRoute("DELETE", [CUSTOMER_ID])).toBeUndefined();
    expect(parseCustomerQuery(new URLSearchParams("status=UNKNOWN"))).toBeUndefined();
    expect(parseCustomerQuery(new URLSearchParams("limit=101"))).toBeUndefined();
    expect(parseCustomerQuery(new URLSearchParams("q=Nguyen&status=ACTIVE"))).toMatchObject({ q: "Nguyen", status: "ACTIVE" });
  });

  it("lists customers through the gateway without leaking private fields", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ items: [ROW], limit: 25, offset: 0, total: 1 }));
    vi.stubGlobal("fetch", fetcher);
    const response = await handleCustomers(request("?q=Nguyen&status=ACTIVE&limit=25&offset=0"), []);
    expect(response.status).toBe(200);
    const body = await response.json();
    expect(body).toMatchObject({ total: 1, limit: 25, offset: 0 });
    expect(body.items[0]).toMatchObject({ id: CUSTOMER_ID, fullName: "Nguyen Van A", status: "ACTIVE" });
    expect(body.items[0]).not.toHaveProperty("date_of_birth");
    expect(body.items[0]).not.toHaveProperty("preferences");
    const [url, options] = fetcher.mock.calls[0] as [URL, RequestInit];
    expect(url.toString()).toContain("https://gateway.test/api/v1/admin/customers?");
    expect(url.searchParams.get("q")).toBe("Nguyen");
    expect((options.headers as Headers).get("Authorization")).toBe("Bearer staff-token");
  });

  it("rejects missing and scoped CUSTOMER_PROFILE_VIEW grants", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session([]));
    expect((await handleCustomers(request(), [])).status).toBe(403);

    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["CUSTOMER_PROFILE_VIEW"],
      [{ permissionCode: "CUSTOMER_PROFILE_VIEW", scopeType: "DEPARTMENT", scopeId: "SALES" }]
    ));
    const response = await handleCustomers(request(), []);
    expect(response.status).toBe(403);
    expect((await response.json()).code).toBe("PERMISSION_DENIED");
  });

  it("returns detail and maps backend 404", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(ROW)));
    const detail = await handleCustomers(request(`/${CUSTOMER_ID}`), [CUSTOMER_ID]);
    expect(detail.status).toBe(200);
    expect((await detail.json()).item.fullName).toBe("Nguyen Van A");

    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json(
      { code: "CUSTOMER_NOT_FOUND", error: "customer profile not found" }, { status: 404 }
    )));
    const missing = await handleCustomers(request(`/${CUSTOMER_ID}`), [CUSTOMER_ID]);
    expect(missing.status).toBe(404);
    expect((await missing.json()).code).toBe("CUSTOMER_NOT_FOUND");
  });
});
