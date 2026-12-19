/** Server-only deployment decision, evaluated per request; not a client flag. */
export function careTicketsEnabled(): boolean {
  return process.env.CARE_TICKETS_ENABLED === "true" && process.env.CUSTOMER_SUPPORT_API_MODE !== "mock";
}
