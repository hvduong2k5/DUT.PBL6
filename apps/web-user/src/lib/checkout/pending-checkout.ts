import { isValidIdempotencyKey, type AcceptCheckoutRequest } from "@/lib/api-contract";
import { parseMvpCheckoutRoute, validateMvpAcceptRequest } from "./validation";

const STORAGE_KEY = "oma.checkout.pending.v1";

export interface PendingCheckout {
  scope: string;
  key: string;
  request: AcceptCheckoutRequest;
  operationId?: string;
  orderId?: string;
}

export function isCheckoutOperationId(value: unknown): value is string {
  return typeof value === "string"
    && parseMvpCheckoutRoute("GET", ["operations", value], new URLSearchParams()).operation === "get-operation";
}

function readPendingCheckout(): PendingCheckout | null {
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const { scope, key, request, operationId, orderId } = JSON.parse(raw);
    const { data } = validateMvpAcceptRequest(request);
    if (typeof scope !== "string" || typeof key !== "string" || !isValidIdempotencyKey(key) || !data
      || (operationId !== undefined && !isCheckoutOperationId(operationId))
      || (orderId !== undefined && !isCheckoutOperationId(orderId))) return null;
    return { scope, key, request: data, operationId, orderId };
  } catch {
    return null;
  }
}

export function restorePendingCheckout(scope: string): PendingCheckout | null {
  const pending = readPendingCheckout();
  return pending?.scope === scope ? pending : null;
}

export function savePendingCheckout(pending: PendingCheckout): boolean {
  try {
    window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(pending));
    return true;
  } catch {
    return false;
  }
}

export function clearPendingCheckout(match: { scope: string; key: string } | { orderId: string }) {
  try {
    const pending = readPendingCheckout();
    if (!pending) return;
    if ("orderId" in match ? pending.orderId === match.orderId
      : pending.scope === match.scope && pending.key === match.key) {
      window.sessionStorage.removeItem(STORAGE_KEY);
    }
  } catch {
    // Checkout can still use the provider's operation state if storage is unavailable.
  }
}
