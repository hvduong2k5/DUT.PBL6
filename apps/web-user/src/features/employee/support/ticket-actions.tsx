"use client";

import { useRef, useState } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { adminSupportService } from "./service";
import { ticketStatusLabels, AdminSupportApiError, type SupportTicketDetail, type TicketStatus } from "./types";

const transitions: Partial<Record<TicketStatus, TicketStatus[]>> = {
  NEW: ["TRIAGED"], ASSIGNED: ["IN_PROGRESS"], IN_PROGRESS: ["WAITING_CUSTOMER", "WAITING_INTERNAL", "RESOLVED"],
  WAITING_CUSTOMER: ["IN_PROGRESS", "RESOLVED"], WAITING_INTERNAL: ["IN_PROGRESS", "RESOLVED"], RESOLVED: ["IN_PROGRESS", "CLOSED"],
};
export function availableActions(detail: Pick<SupportTicketDetail, "status" | "assigneeLabel">, employeeId: string, permitted: (permission: string) => boolean) {
  const { status, assigneeLabel } = detail;
  const mine = assigneeLabel === employeeId;
  const actions: Array<[string, string]> = [];
  if (status === "CLOSED") return actions;
  if (!assigneeLabel && (status === "NEW" || status === "TRIAGED") && permitted("TICKET_CLAIM")) {
    actions.push(["claim", "Nhận xử lý"]);
  }
  if (mine && ["ASSIGNED", "IN_PROGRESS", "WAITING_CUSTOMER", "WAITING_INTERNAL"].includes(status) && permitted("TICKET_REPLY")) {
    actions.push(["messages", "Phản hồi khách"]);
  }
  if (permitted("TICKET_NOTE_WRITE")) actions.push(["internal-notes", "Ghi chú nội bộ"]);
  if (transitions[status] && (mine || (!assigneeLabel && status === "NEW")) && permitted("TICKET_TRANSITION")) {
    actions.push(["transitions", "Chuyển trạng thái"]);
  }
  if (mine && status === "ASSIGNED" && permitted("TICKET_CLAIM")) actions.push(["release", "Trả về hàng đợi"]);
  return actions;
}

export function TicketActions({ detail, onChanged }: { detail: SupportTicketDetail; onChanged: (value: SupportTicketDetail) => void }) {
  const { hasPermission, session } = useEmployeeSession();
  const [action, setAction] = useState("claim"); const [content, setContent] = useState(""); const [target, setTarget] = useState("");
  const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [success, setSuccess] = useState("");
  const pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const [refreshNeeded, setRefreshNeeded] = useState(false);
  const options = availableActions(detail, session.employee.employeeId, hasPermission);
  const selected = options.some(([code]) => code === action) ? action : options[0]?.[0];
  async function refresh() {
    setBusy(true);
    try {
      onChanged(await adminSupportService.ticket(detail.ticketId));
      setRefreshNeeded(false);
      setError("");
    } catch {
      setRefreshNeeded(true);
      setError("Chưa tải được phiên bản mới. Hãy tải lại trước khi thao tác tiếp.");
    } finally { setBusy(false); }
  }
  if (refreshNeeded) return <section><p role="status">{success}</p><p role="alert">{error}</p>
    <button disabled={busy} onClick={() => void refresh()}>Tải lại chi tiết</button></section>;
  if (!selected) return <p>{detail.status === "CLOSED" ? "Yêu cầu đã đóng." : "Bạn chỉ có thể xem yêu cầu này."}</p>;
  async function submit(event: React.FormEvent) {
    event.preventDefault(); if (busy) return; setError(""); setSuccess("");
    const body = selected === "messages" || selected === "internal-notes" ? { content: content.trim() } : { expected_version: detail.revision, reason: content.trim(), ...(selected === "transitions" ? { to_status: target } : {}) };
    const fingerprint = JSON.stringify([detail.ticketId, selected, body]);
    if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
    setBusy(true);
    try {
      await adminSupportService.action(detail.ticketId, selected, body, pending.current.key);
      // The write succeeded: never retry it if the subsequent read fails.
      pending.current = null; setContent(""); setTarget(""); setSuccess("Đã lưu thao tác.");
      await refresh();
    } catch (cause) {
      if (cause instanceof AdminSupportApiError && cause.status === 409) {
        pending.current = null;
        await refresh();
      }
      setError(cause instanceof Error ? cause.message : "Không thể xử lý Ticket.");
    } finally { setBusy(false); }
  }
  return <section className="ticket-actions"><h3>Xử lý yêu cầu</h3><form onSubmit={event => void submit(event)}>
    <label>Thao tác <select value={selected} disabled={busy} onChange={event => { setAction(event.target.value); setContent(""); setTarget(""); setError(""); setSuccess(""); }}>{options.map(([code, label]) => <option key={code} value={code}>{label}</option>)}</select></label>
    {selected === "transitions" ? <label>Trạng thái mới <select required value={target} disabled={busy} onChange={event => setTarget(event.target.value)}><option value="">Chọn trạng thái</option>{(transitions[detail.status] ?? []).map(status => <option key={status} value={status}>{ticketStatusLabels[status]}</option>)}</select></label> : null}
    <label>{selected === "messages" ? "Nội dung gửi khách" : selected === "internal-notes" ? "Ghi chú chỉ nhân viên đọc được" : "Lý do"}<textarea required maxLength={selected === "messages" || selected === "internal-notes" ? 10000 : 500} value={content} disabled={busy} onChange={event => setContent(event.target.value)} /></label>
    <button className="admin-primary-button" disabled={busy || !content.trim() || selected === "transitions" && !target}>{busy ? "Đang lưu…" : "Xác nhận"}</button>
    {error ? <p role="alert">{error}</p> : null}{success ? <p role="status">{success}</p> : null}
    <small>Chỉ phản hồi khách mới xuất hiện trong cuộc trò chuyện của khách hàng.</small>
  </form></section>;
}
