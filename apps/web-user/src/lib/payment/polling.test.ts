import { expect, it } from "vitest";
import { PublicApiError } from "@/lib/api-contract/error";
import { paymentRetryDelay } from "./polling";

function failure(status: number) {
  return new PublicApiError(status, { code: "CUSTOMER_MAPPING_UNAVAILABLE", message: "Unavailable", requestId: "qa" });
}

it("backs off after a temporary profile failure and caps retries", () => {
  expect([0, 1, 2, 3, 4].map(n => paymentRetryDelay(failure(503), n)))
    .toEqual([5000, 10000, 20000, 40000, null]);
  expect(paymentRetryDelay(failure(429), 0)).toBe(5000);
  expect(paymentRetryDelay(new TypeError("Failed to fetch"), 0)).toBe(5000);
});

it.each([400, 401, 403, 404, 409])("does not retry HTTP %i", status => {
  expect(paymentRetryDelay(failure(status), 0)).toBeNull();
});
