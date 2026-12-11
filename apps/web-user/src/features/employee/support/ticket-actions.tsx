"use client";

import { useRef, useState } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { adminSupportService } from "./service";
import { AdminSupportApiError, type SupportTicketDetail, type TicketStatus } from "./types";

const transitions: Partial<Record<TicketStatus, TicketStatus[]>> = {
  NEW: ["TRIAGED"], ASSIGNED: ["IN_PROGRESS"], IN_PROGRESS: ["WAITING_CUSTOMER", "WAITING_INTERNAL", "RESOLVED"],
  WAITING_CUSTOMER: ["IN_PROGRESS", "RESOLVED"], WAITING_INTERNAL: ["IN_PROGRESS", "RESOLVED"], RESOLVED: ["IN_PROGRESS", "CLOSED"],
};
export function TicketActions({ detail, onChanged }: { detail: SupportTicketDetail; onChanged: (value: SupportTicketDetail) => void }) {
  const { hasPermission } = useEmployeeSession();
  const [action, setAction] = useState("claim"); const [content, setContent] = useState(""); const [target, setTarget] = useState("");
  const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [success, setSuccess] = useState("");
  const pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const options = [["claim", "Tự nhận Ticket", "TICKET_CLAIM"], ["internal-notes", "Ghi chú nội bộ", "TICKET_NOTE_WRITE"], ["messages", "Phản hồi khách", "TICKET_REPLY"], ["transitions", "Chuyển trạng thái", "TICKET_TRANSITION"]].filter(([, , permission]) => hasPermission(permission));
  if (!options.length) return null;
  const selected = options.some(([code]) => code === action) ? action : options[0][0];
  async function submit(event: React.FormEvent) {
    event.preventDefault(); if (busy) return; setError(""); setSuccess("");
    const body = selected === "messages" || selected === "internal-notes" ? { content: content.trim() } : { expected_version: detail.revision, reason: content.trim(), ...(selected === "transitions" ? { to_status: target } : {}) };
    const fingerprint = JSON.stringify([detail.ticketId, selected, body]);
    if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
    setBusy(true);
    try {
      await adminSupportService.action(detail.ticketId, selected, body, pending.current.key);
      // The write succeeded: never retry it if the subsequent read fails.
      pending.current = null; setContent(""); setTarget(""); setSuccess("Đã lưu thao tác. Đang tải phiên bản mới…");
      onChanged(await adminSupportService.ticket(detail.ticketId)); setSuccess("Đã cập nhật Ticket.");
    } catch (cause) {
      if (cause instanceof AdminSupportApiError && cause.status === 409) {
        pending.current = null;
        try { onChanged(await adminSupportService.ticket(detail.ticketId)); } catch { /* Keep the original conflict visible. */ }
      }
      setError(cause instanceof Error ? cause.message : "Không thể xử lý Ticket.");
    } finally { setBusy(false); }
  }
  return <section><h3>Thao tác Ticket</h3><form onSubmit={event => void submit(event)}>
    <label>Thao tác <select value={selected} disabled={busy} onChange={event => { setAction(event.target.value); setContent(""); setTarget(""); setError(""); setSuccess(""); }}>{options.map(([code, label]) => <option key={code} value={code}>{label}</option>)}</select></label>
    {selected === "transitions" ? <label>Trạng thái mới <select required value={target} disabled={busy} onChange={event => setTarget(event.target.value)}><option value="">Chọn trạng thái</option>{(transitions[detail.status] ?? []).map(status => <option key={status}>{status}</option>)}</select></label> : null}
    <label>{selected === "messages" || selected === "internal-notes" ? "Nội dung" : "Lý do"}<textarea required maxLength={selected === "messages" || selected === "internal-notes" ? 10000 : 500} value={content} disabled={busy} onChange={event => setContent(event.target.value)} /></label>
    <button className="admin-primary-button" disabled={busy || !content.trim() || selected === "transitions" && !target}>{busy ? "Đang lưu…" : "Xác nhận"}</button>
    {error ? <p role="alert">{error}</p> : null}{success ? <p role="status">{success}</p> : null}
    <small>Phản hồi chỉ gửi trong ứng dụng. Backend kiểm tra quyền, người phụ trách và phiên bản; không phân công người khác tại đây.</small>
  </form></section>;
}
