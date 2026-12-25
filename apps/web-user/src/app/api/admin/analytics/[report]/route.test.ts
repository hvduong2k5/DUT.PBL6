import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { NextRequest } from "next/server";
import { requireEmployeeSession } from "@/features/employee/auth/server";
import type { EmployeeSession } from "@/features/employee/auth/types";
import { GET } from "./route";

vi.mock("@/features/employee/auth/server", async (importOriginal) => ({
  ...await importOriginal<typeof import("@/features/employee/auth/server")>(),
  requireEmployeeSession: vi.fn()
}));

function session(permissions: string[], grants?: unknown) {
  return {
    permissions,
    ...(grants ? { permissionGrants: grants } : {}),
    scopes: []
  } as unknown as EmployeeSession;
}

function request() {
  return new NextRequest("https://store.test/api/admin/analytics/workbench", {
    headers: { Cookie: "oma_access_token=staff-jwt" }
  });
}

const params = { params: Promise.resolve({ report: "workbench" }) };

describe("analytics report BFF gate", () => {
  beforeEach(() => {
    vi.stubEnv("ANALYTICS_ADMIN_UPSTREAM_URL", "https://analytics.test/admin/analytics");
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.resetAllMocks();
  });

  it("accepts GLOBAL ANALYTICS_SUPPLY_VIEW without the inventory pair", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["ANALYTICS_SUPPLY_VIEW"],
      [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "GLOBAL", scopeId: null }]
    ));
    const fetcher = vi.fn().mockResolvedValue(Response.json({ status: "READY" }));
    vi.stubGlobal("fetch", fetcher);
    const response = await GET(request(), params);
    expect(response.status).toBe(200);
    expect(fetcher.mock.calls[0][0]).toBe("https://analytics.test/admin/analytics/supply/workbench");
  });

  it("rejects a scoped ANALYTICS_SUPPLY_VIEW grant", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(
      ["ANALYTICS_SUPPLY_VIEW"],
      [{ permissionCode: "ANALYTICS_SUPPLY_VIEW", scopeType: "WAREHOUSE", scopeId: "WH-1" }]
    ));
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    expect((await GET(request(), params)).status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });

  it("keeps accepting the legacy inventory pair", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(["INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"]));
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(Response.json({ status: "READY" })));
    expect((await GET(request(), params)).status).toBe(200);
  });

  it("rejects half of the legacy pair", async () => {
    vi.mocked(requireEmployeeSession).mockResolvedValue(session(["BATCH_VIEW"]));
    const fetcher = vi.fn();
    vi.stubGlobal("fetch", fetcher);
    expect((await GET(request(), params)).status).toBe(403);
    expect(fetcher).not.toHaveBeenCalled();
  });
});
