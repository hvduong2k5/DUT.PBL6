"use client";

import { useEffect, useRef, useState } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { caseIdPattern } from "./model";
import { parsePickupJson, parsePickupStatus, preparePickupCommand, type PendingPickupCommand, type PickupStatus } from "./pickup-model";

function errorMessage(status: number) {
  if (status === 401) return "Phiên hết hạn. Đăng nhập lại và giữ nguyên yêu cầu chưa rõ kết quả.";
  if (status === 403) return "Không đủ quyền hoặc phạm vi để thao tác pickup.";
  if (status === 409) return "Xung đột phiên bản hoặc yêu cầu. Tải lại và đối soát; không tự đổi khóa để vượt xung đột.";
  if (status === 404) return "Không có job hoặc tính năng chưa bật. Không tự tạo lại quyết định hay vận đơn.";
  return "Chưa rõ kết quả; yêu cầu có thể đã lưu. Giữ nguyên yêu cầu cũ để đối soát hoặc gửi lại.";
}
export function PickupSnapshot({ value }: { value: PickupStatus }) {
  return <section className="wr-snapshot" aria-label="Trạng thái phục hồi pickup">
    <p role="status">{value.status === "CONFIRMED" ? "Đã gắn mã chuyến hoàn vào hồ sơ." : value.status === "PENDING" ? "Đã nhận yêu cầu — đang chờ xử lý, chưa xác nhận tạo chuyến." : "Cần đối soát lỗi và kết quả vận chuyển trước khi gửi lại."}</p>
    <p>Quyết định: {value.decision_id}</p><p>Phiên bản job {value.revision} · Lượt thử {value.attempts}/8</p>
    {value.failure_code && <p>Mã xử lý: {value.failure_code}</p>}
    {value.status === "PENDING" && <p>Lần thử tiếp theo: {value.next_attempt_at}</p>}
    {value.confirmed_at && <p>Thời điểm gắn mã: {value.confirmed_at}</p>}
    <p>Mã chuyến không xác nhận đã lấy hàng, kiểm nhận, nhập tồn hoặc hoàn tiền.</p>
  </section>;
}

// A persistent workspace sibling: selecting a different case does not discard an
// uncertain command. No keys/reasons/tokens are put in browser persistent storage.
export function PickupRecoveryPanel() {
  const { hasPermission } = useEmployeeSession();
  const [input, setInput] = useState(""); const [id, setId] = useState("");
  const [status, setStatus] = useState<PickupStatus>(); const [reason, setReason] = useState("");
  const [confirmed, setConfirmed] = useState(false); const [pending, setPending] = useState<PendingPickupCommand>();
  const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [wait, setWait] = useState(0);
  const inFlight = useRef(false);
  useEffect(() => {
    if (!pending) return;
    const prevent = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", prevent); return () => window.removeEventListener("beforeunload", prevent);
  }, [pending]);
  useEffect(() => { if (wait <= 0) return; const timer = setTimeout(() => setWait(value => value - 1), 1000); return () => clearTimeout(timer); }, [wait]);
  if (!hasPermission("RETURN_CASE_VIEW")) return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem pickup.</p></section>;
  function cooldown(response: Response) { const value = response.headers.get("retry-after"); if (value && /^[0-9]{1,6}$/u.test(value)) setWait(Math.min(Number(value), 3600)); }
  async function lookup() {
    if (inFlight.current || wait > 0) return;
    const target = pending?.id ?? input.trim();
    if (!caseIdPattern.test(target)) { setError("Nhập mã hồ sơ đổi trả hợp lệ."); return; }
    inFlight.current = true; setBusy(true); setError(""); setStatus(undefined); setConfirmed(false); setId(target);
    try {
      const response = await fetch(`/api/admin/care-returns/cases/${target}/pickup-recovery`, { cache: "no-store", signal: AbortSignal.timeout(15000) }); cooldown(response);
      if (!response.ok) throw new Error(errorMessage(response.status));
      const value = parsePickupStatus(parsePickupJson(await response.text()), target, pending?.decision); setStatus(value);
      if (value.status === "CONFIRMED") { setPending(undefined); setReason(""); }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không tải được trạng thái."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  async function send() {
    if (inFlight.current || wait > 0 || !hasPermission("RETURN_CASE_DECIDE")) return;
    let command = pending;
    try {
      if (!command) {
        if (!status || input.trim() !== id) throw new Error("Tra cứu đúng hồ sơ trước khi gửi lại.");
        command = preparePickupCommand(id, reason, confirmed, status);
      }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kiểm tra dữ liệu."); return; }
    inFlight.current = true; setBusy(true); setPending(command); setError("");
    try {
      const response = await fetch(`/api/admin/care-returns/cases/${command.id}/pickup-recovery/retry`, {
        method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": command.key }, body: command.body, cache: "no-store", signal: AbortSignal.timeout(15000),
      }); cooldown(response);
      if (!response.ok) throw new Error(errorMessage(response.status));
      const value = parsePickupStatus(parsePickupJson(await response.text()), command.id, command.decision);
      if (response.status !== (value.status === "CONFIRMED" ? 200 : 202)) throw new Error("Phản hồi không hợp lệ; giữ nguyên yêu cầu cũ.");
      setStatus(value); setPending(undefined); setReason(""); setConfirmed(false);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Chưa rõ kết quả; giữ nguyên yêu cầu cũ."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  return <section className="wr-panel" aria-label="Phục hồi tạo chuyến lấy hàng hoàn"><header className="wr-panel-head"><span className="wr-eyebrow">Hồ sơ đổi trả · Chuyến lấy hàng</span><h2>Phục hồi tạo chuyến lấy hàng hoàn</h2><p>Tra cứu bằng mã hồ sơ đổi trả. Chỉ gửi lại sau khi kiểm tra quyết định và kết quả vận chuyển theo danh tính gốc.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ pickup <input placeholder="Dán mã vào đây" value={input} disabled={busy || !!pending} onChange={event => { setInput(event.target.value); setStatus(undefined); setConfirmed(false); setReason(""); }} /></label>
    <button type="button" className="admin-secondary-button" disabled={busy || wait > 0} onClick={() => void lookup()}>{busy ? "Đang xử lý…" : "Tra cứu / tải lại chuyến lấy hàng"}{wait > 0 ? ` (${wait}s)` : ""}</button>
    </div>
    {error && <p className="wr-message" role="alert">{error}</p>}{status && <PickupSnapshot value={status} />}
    {pending && <section className="wr-snapshot"><p>Đang giữ yêu cầu chưa rõ kết quả. Không rời trang hoặc tạo yêu cầu khác.</p><button type="button" className="admin-secondary-button" disabled={busy || wait > 0 || !hasPermission("RETURN_CASE_DECIDE")} onClick={() => void send()}>Gửi lại đúng yêu cầu pickup cũ</button></section>}
    {!pending && status?.status === "REVIEW_REQUIRED" && hasPermission("RETURN_CASE_DECIDE") && <fieldset className="wr-form" disabled={busy}>
      <legend>Gửi lại sau đối soát</legend><label className="wr-field">Lý do đối soát <textarea value={reason} onChange={event => setReason(event.target.value)} /></label>
      <label className="wr-check"><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />Tôi đã kiểm tra lỗi và kết quả Shipping; không sửa quyết định, địa chỉ hoặc khóa tạo chuyến.</label>
      <button type="button" className="admin-primary-button" disabled={!confirmed || !reason.trim() || wait > 0} onClick={() => void send()}>Xác nhận gửi lại yêu cầu lấy hàng theo phiên bản</button>
    </fieldset>}
    {!hasPermission("RETURN_CASE_DECIDE") && <p className="wr-viewonly">Chỉ xem: cần quyền quyết định hồ sơ đổi trả phạm vi toàn hệ thống để gửi lại.</p>}
    <p className="wr-note">Không tạo lại quyết định, không xác nhận hàng đã về kho và không thực thi hoàn tiền. Mất trang/khóa đang chờ cần đối soát thủ công.</p>
  </section>;
}
