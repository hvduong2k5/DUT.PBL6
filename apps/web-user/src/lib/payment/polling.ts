import { PublicApiError } from "@/lib/api-contract/error";

// Only retry reads. Never repeat checkout or a payment action.
export function paymentRetryDelay(error: unknown, failures: number): number | null {
  if (error instanceof PublicApiError) {
    if (![408, 429, 500, 502, 503, 504].includes(error.status)) return null;
  } else if (!(error instanceof TypeError)) {
    return null;
  }
  return [5_000, 10_000, 20_000, 40_000][failures] ?? null;
}
