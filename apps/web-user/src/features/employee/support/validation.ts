export function parseAdminSupportPath(path: string[]) {
  if (path.length === 5 && path[0] === "tickets" && path[2] === "attachments" && path[4] === "access" && [path[1], path[3]].every(id => /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u.test(id))) return { kind: "ticket-attachment" as const, ticketId: path[1], fileId: path[3] };
  if (path.length === 3 && path[0] === "tickets" && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/u.test(path[1]) && ["claim", "release", "internal-notes", "messages", "transitions"].includes(path[2])) return { kind: "ticket-action" as const, ticketId: path[1], action: path[2] };
  if (path.length === 1 && path[0] === "tickets") return { kind: "ticket-list" as const };
  if (path.length === 2 && path[0] === "tickets" && path[1]) return { kind: "ticket-detail" as const, ticketId: path[1] };
  return { kind: "invalid" as const };
}
