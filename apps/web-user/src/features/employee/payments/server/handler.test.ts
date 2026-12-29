import { NextRequest } from "next/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { handleAdminPayments } from "./handler";

const permissions = ["PAYMENT_VIEW", "PAYMENT_REFUND_VIEW", "PAYMENT_SENSITIVE_VIEW"];
vi.mock("@/features/employee/auth/server", () => ({
  requireEmployeeSession: async () => ({ permissions }),
  EmployeeAuthorizationError: class extends Error {},
}));
vi.mock("@/lib/auth/oidc-config", () => ({ usesIdentityBff: () => true, publicWebOrigin: () => "https://shop.test" }));
vi.mock("@/lib/auth/server-credential", () => ({ applyTrustedSessionCookie: vi.fn() }));
const queue = "care-refund-requests";
const requestId = "55555555-1111-4222-8333-000000000001";
const data = { beneficiaryAccount: "0000", beneficiaryBank: "QA", beneficiaryHolder: "QA", reason: "Test" };
const api = vi.fn();
function submit(body: object, origin = "https://shop.test") {
  return handleAdminPayments(new NextRequest("https://shop.test", {
    method: "POST", headers: { origin }, body: JSON.stringify(body),
  }), [queue, requestId, "approvals"]);
}
beforeEach(() => vi.stubGlobal("fetch", api));
afterEach(() => {
  permissions.length = 3;
  api.mockReset();
  vi.unstubAllGlobals();
});
it("requires approval permission and a trusted origin, rejecting client overrides of the receipt or amount", async () => {
  expect((await submit(data)).status).toBe(403);
  permissions.push("PAYMENT_REFUND_APPROVE");
  expect((await submit(data, "https://other.test")).status).toBe(403);
  for (const extra of [{ amount: 1 }, { receiptId: requestId }, { reason: " " }]) {
    expect((await submit({ ...data, ...extra })).status).toBe(400);
  }
  expect(api).not.toHaveBeenCalled();
});
it("only exposes the queue summary and disables caching", async () => {
  api.mockResolvedValue(Response.json({ items: [{
    request_id: requestId, order_id: "order", currency: "VND", amount_minor: 25000,
    state: "REQUESTED", beneficiary_account: "hidden", receipt_id: "hidden",
  }] }));
  const response = await handleAdminPayments(new NextRequest("https://shop.test"), [queue]);
  expect(response.headers.get("cache-control")).toContain("no-store");
  expect(await response.json()).toEqual({ items: [{
    requestId, orderId: "order", amount: 25000, state: "REQUESTED", approvalId: null, refundId: null,
  }] });
});
