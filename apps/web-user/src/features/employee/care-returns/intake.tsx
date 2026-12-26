"use client";

import { useEffect, useRef, useState } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { caseIdPattern } from "./model";
import { parseIntakeStatus, prepareIntakeCommand, type IntakeStatus, type PendingIntakeCommand } from "./intake-model";

function errorMessage(status: number) {
  if (status === 401) return "Phiên hết hạn. Đăng nhập lại; không đổi nội dung hoặc khóa của yêu cầu chưa rõ kết quả.";
  if (status === 403) return "Không đủ quyền hoặc phạm vi. Không có xác nhận Order đã gỡ chặn.";
  if (status === 409) return "Xung đột danh tính hủy hoặc phiên bản. Tra cứu lại và chuyển người phụ trách kiểm tra; không đổi khóa để vượt xung đột.";
  if (status === 404) return "Không tìm thấy intake hoặc tính năng chưa bật. Không suy ra Order đã gỡ chặn.";
  return "Chưa xác nhận được kết quả. Yêu cầu có thể đã lưu; chỉ gửi lại đúng yêu cầu cũ.";
}
export function IntakeSnapshot({ value }: { value: IntakeStatus }) {
  return <section className="wr-snapshot" aria-label="Trạng thái hủy intake">
    <p role="status">{value.status === "CONFIRMED" ? "Đơn hàng đã xác nhận xử lý hủy tiếp nhận." : value.status === "PENDING" ? "Đã ghi nhận — đang chờ xác nhận từ hệ thống đơn hàng, chưa được coi là đã gỡ chặn." : "Cần kiểm tra lại trước khi gửi lại; chưa có xác nhận đơn hàng đã gỡ chặn."}</p>
    <p>Phiên bản {value.revision} · Số lần thử {value.attempts}/8</p>
    {value.failure_code && <p>Mã xử lý: {value.failure_code}</p>}
    {value.status === "PENDING" && <p>Lần thử tiếp theo: {value.next_attempt_at}</p>}
    {value.confirmed_at && <p>Thời điểm xác nhận: {value.confirmed_at}</p>}
    <p>Thao tác này không hủy đơn hàng, không đóng các hồ sơ đổi trả khác, không hoàn tiền hoặc nhập lại tồn kho. Đơn vẫn có thể bị chặn bởi hồ sơ khác.</p>
  </section>;
}

export function IntakeCancellationPanel() {
  const { hasPermission } = useEmployeeSession();
  const [input, setInput] = useState(""); const [id, setId] = useState("");
  const [status, setStatus] = useState<IntakeStatus>(); const [checked, setChecked] = useState(false);
  const [reason, setReason] = useState(""); const [confirmed, setConfirmed] = useState(false);
  const [pending, setPending] = useState<PendingIntakeCommand>(); const [busy, setBusy] = useState(false);
  const [error, setError] = useState(""); const [wait, setWait] = useState(0); const inFlight = useRef(false);
  useEffect(() => {
    if (!pending) return;
    const prevent = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", prevent); return () => window.removeEventListener("beforeunload", prevent);
  }, [pending]);
  useEffect(() => {
    if (wait <= 0) return;
    const timer = setTimeout(() => setWait(value => value - 1), 1000); return () => clearTimeout(timer);
  }, [wait]);
  if (!hasPermission("RETURN_CASE_VIEW")) return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem intake.</p></section>;
  async function lookup() {
    if (inFlight.current) return;
    const target = pending ? pending.id : input.trim();
    if (!caseIdPattern.test(target)) { setError("Nhập UUID intake hợp lệ từ công cụ đối soát."); return; }
    inFlight.current = true; setBusy(true); setError(""); setChecked(false); setStatus(undefined); setId(target);
    try {
      const response = await fetch(`/api/admin/care-returns/intakes/${target}/cancellation`, { cache: "no-store", signal: AbortSignal.timeout(15000) });
      if (response.status === 404) { setChecked(true); setError("Chưa có job hủy hoặc tính năng chưa bật. Đây không phải bằng chứng Order đã gỡ chặn."); return; }
      if (!response.ok) throw new Error(errorMessage(response.status));
      const value = parseIntakeStatus(await response.json(), target); setStatus(value); setChecked(true);
      if (value.status === "CONFIRMED") setPending(undefined);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không tải được trạng thái."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  async function send() {
    if (inFlight.current || wait > 0 || !hasPermission("RETURN_CASE_REVIEW")) return;
    let command = pending;
    try {
      if (!command) {
        if (!checked || input.trim() !== id) throw new Error("Tra cứu lại đúng mã intake trước khi thao tác.");
        command = prepareIntakeCommand(id, reason, confirmed, status);
      }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kiểm tra dữ liệu."); return; }
    inFlight.current = true; setBusy(true); setPending(command); setError("");
    try {
      const response = await fetch(`/api/admin/care-returns/intakes/${command.id}/cancellation${command.retry ? "/retry" : ""}`, {
        method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": command.key }, body: command.body, cache: "no-store", signal: AbortSignal.timeout(15000),
      });
      const retry = response.headers.get("retry-after"); if (retry && /^[0-9]{1,6}$/u.test(retry)) setWait(Math.min(Number(retry), 3600));
      if (!response.ok) throw new Error(errorMessage(response.status));
      const value = parseIntakeStatus(await response.json(), command.id);
      if (response.status !== (value.status === "CONFIRMED" ? 200 : 202)) throw new Error("Phản hồi không hợp lệ; giữ nguyên yêu cầu cũ.");
      setStatus(value); setChecked(true); setPending(undefined); setReason(""); setConfirmed(false);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Chưa rõ kết quả; giữ nguyên yêu cầu cũ."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  const actionable = !status || status.status === "REVIEW_REQUIRED";
  return <section className="wr-panel" aria-label="Hủy intake chưa thành hồ sơ"><header className="wr-panel-head"><span className="wr-eyebrow">Hồ sơ đổi trả · Tiếp nhận</span><h2>Hủy intake chưa thành hồ sơ</h2><p>Nhập mã tiếp nhận do công cụ đối soát cung cấp. Không dùng chức năng này để hủy hồ sơ đổi trả đã tạo.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã intake <input placeholder="Dán mã vào đây" value={input} disabled={busy || !!pending} onChange={event => { setInput(event.target.value); setChecked(false); setStatus(undefined); setConfirmed(false); }} /></label>
    <button type="button" className="admin-secondary-button" disabled={busy} onClick={() => void lookup()}>{busy ? "Đang xử lý…" : "Tra cứu / tải lại trạng thái"}</button>
    </div>
    {error && <p className="wr-message" role="alert">{error}</p>}
    {status && <IntakeSnapshot value={status} />}
    {pending && <section className="wr-snapshot"><p>Đang giữ nguyên yêu cầu chưa rõ kết quả. Không rời trang hoặc tạo yêu cầu khác.</p><button type="button" className="admin-secondary-button" disabled={busy || wait > 0 || !hasPermission("RETURN_CASE_REVIEW")} onClick={() => void send()}>Gửi lại đúng yêu cầu cũ{wait > 0 ? ` (${wait}s)` : ""}</button></section>}
    {!pending && checked && actionable && hasPermission("RETURN_CASE_REVIEW") && <fieldset className="wr-form" disabled={busy}>
      <legend>{status ? "Gửi lại sau khi đã kiểm tra lỗi" : "Yêu cầu hủy tiếp nhận"}</legend>
      <label className="wr-field">Lý do <textarea value={reason} onChange={event => setReason(event.target.value)} /></label>
      <label className="wr-check"><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />Tôi đã kiểm tra đúng mã intake và hiểu đây không phải thao tác hủy đơn hoặc hoàn tiền.</label>
      <button type="button" className="admin-primary-button" disabled={!confirmed || !reason.trim()} onClick={() => void send()}>{status ? "Xác nhận gửi lại theo phiên bản hiện tại" : "Xác nhận hủy tiếp nhận"}</button>
    </fieldset>}
    {!hasPermission("RETURN_CASE_REVIEW") && <p className="wr-viewonly">Chỉ xem: cần quyền xem xét hồ sơ đổi trả phạm vi toàn hệ thống để hủy hoặc gửi lại.</p>}
  </section>;
}
