// Compact only technical UUIDs in summaries. Business codes stay verbatim.
// Use the original value for lookups, evidence and confirmation dialogs.
export function displayReference(value: string) {
  return /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(value)
    ? `${value.slice(0, 8)}…${value.slice(-4)}`
    : value;
}
