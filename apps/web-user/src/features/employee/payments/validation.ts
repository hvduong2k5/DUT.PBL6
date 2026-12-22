export function parseAdminPaymentPath(path: string[]) {
  if (path[0] === "care-refund-requests") {
    if (path.length === 1) return { kind: "care-queue" as const };
    if (path.length === 3 && path[2] === "approvals" && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(path[1])) {
      return { kind: "care-approve" as const, requestId: path[1] };
    }
    return { kind: "invalid" as const };
  }
  if (path.length === 1 && path[0] === "cod-settlements") return { kind: "cod" as const };
  if (path.length === 1 && path[0] === "step-up-status") return { kind: "step-up-status" as const };
  if (path.length === 1 && path[0] === "cases") return { kind: "case-list" as const };
  if (path.length === 2 && path[0] === "cases" && path[1]) return { kind: "case-detail" as const, caseId: path[1] };
  if (path.length === 3 && path[0] === "cases" && path[1] && path[2] === "assign") return { kind: "case-assign" as const, caseId: path[1] };
  if (path.length === 3 && path[0] === "cases" && path[1] && path[2] === "resolve") return { kind: "case-resolve" as const, caseId: path[1] };
  if (path.length === 3 && path[0] === "cases" && path[1] && path[2] === "decisions") return { kind: "case-decisions" as const, caseId: path[1] };
  if (path.length === 1 && path[0] === "refunds") return { kind: "refund-list" as const };
  if (path.length === 2 && path[0] === "refunds" && path[1]) return { kind: "refund-detail" as const, refundId: path[1] };
  if (path.length === 3 && path[0] === "refunds" && path[1] && path[2] === "evidence") return { kind: "refund-evidence" as const, refundId: path[1] };
  if (path.length === 3 && path[0] === "refunds" && path[1] && path[2] === "verify") return { kind: "refund-verify" as const, refundId: path[1] };
  if (path.length === 3 && path[0] === "refunds" && path[1] && ["claim", "start", "report-uncertain", "retry-attempt", "cancel-obligation"].includes(path[2])) return { kind: "refund-action" as const, refundId: path[1], action: path[2] };
  if (path.length === 1 && path[0] === "refund-approvals") return { kind: "refund-approvals" as const };
  if (path.length === 3 && path[0] === "refund-approvals" && path[1] && path[2] === "withdraw") return { kind: "refund-approval-withdraw" as const, approvalId: path[1] };
  if (path.length === 3 && path[0] === "refund-approvals" && path[1] && path[2] === "accept") return { kind: "refund-approval-accept" as const, approvalId: path[1] };
  if (path.length === 1 && path[0] === "refund-evidence") return { kind: "refund-evidence-records" as const };
  if (path.length === 1 && path[0] === "evidence") return { kind: "evidence-create" as const };
  if (path.length === 2 && path[0] === "evidence" && path[1]) return { kind: "evidence-view" as const, evidenceId: path[1] };
  if (path.length === 3 && path[0] === "evidence" && path[1] && path[2] === "content") return { kind: "evidence-content" as const, evidenceId: path[1] };
  if (path.length === 3 && path[0] === "evidence" && path[1] && path[2] === "download") return { kind: "evidence-download" as const, evidenceId: path[1] };
  return { kind: "invalid" as const };
}
