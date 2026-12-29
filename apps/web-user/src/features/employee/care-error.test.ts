import { describe, expect, it } from "vitest";
import { careErrorMessage } from "./care-error";

describe("careErrorMessage", () => {
  it("only Identity session codes ask to log in again", () => {
    expect(careErrorMessage(401, "UNAUTHENTICATED")).toContain("đăng nhập lại");
    expect(careErrorMessage(401, "AUTH_REQUIRED")).toContain("đăng nhập lại");
  });
  it("upstream Care auth rejection is not an expired session", () => {
    const message = careErrorMessage(502, "CARE_UPSTREAM_AUTH_REJECTED");
    expect(message).toContain("vẫn còn hiệu lực");
    expect(message).toContain("CARE_OIDC_ISSUER");
    expect(message).not.toContain("hết hạn");
  });
  it("unconfigured Care staff auth names the missing env", () => {
    expect(careErrorMessage(503, "CARE_STAFF_AUTH_NOT_CONFIGURED")).toContain("CARE_OIDC_ISSUER");
  });
  it("invalid upstream response names the relay URL to check", () => {
    const message = careErrorMessage(502, "CARE_INVALID_RESPONSE");
    expect(message).toContain("CARE_INVALID_RESPONSE");
    expect(message).toContain("IDENTITY_CARE_API_URL");
    expect(message).toContain("vẫn còn hiệu lực");
  });
  it("Care internal error surfaces its code", () => {
    expect(careErrorMessage(500, "INTERNAL_ERROR")).toContain("INTERNAL_ERROR");
  });
});
