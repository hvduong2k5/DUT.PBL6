/** Server-only deployment decision, evaluated per request; not a client flag. */
export function careTicketsEnabled(): boolean {
  return process.env.CARE_TICKETS_ENABLED === "true" && process.env.CUSTOMER_SUPPORT_API_MODE !== "mock";
}

export function careReturnCreateEnabled(): boolean {
  return ["CARE_RETURNS_ENABLED", "CARE_RETURN_OPTIONS_ENABLED", "CARE_RETURN_INTAKE_HISTORY_ENABLED", "CARE_RETURN_CREATE_ENABLED", "CARE_RETURN_CREATE_FORM_ENABLED"]
    .every(flag => process.env[flag] === "true");
}
