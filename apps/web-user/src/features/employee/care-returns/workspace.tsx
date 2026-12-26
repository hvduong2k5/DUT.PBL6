"use client";

import { exchangeProgress } from "@/features/care-returns/model";
import { useEffect, useRef, useState } from "react";
import { displayReference } from "../display-reference";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { statusLabels } from "@/features/care-returns/model";
import { buildAction, prepareAction, returnStatuses, type DecisionDraftLine, type PendingAction, type ReturnAction, type StaffReturnCase } from "./model";
import styles from "./workspace.module.css";
import { ReturnEvidence } from "./evidence";
import { ReturnShipment } from "./shipment";
import { careErrorMessage } from "@/features/employee/care-error";

const api = "/api/admin/care-returns/cases";
// Code-aware: an upstream Care auth fault (502 CARE_UPSTREAM_AUTH_REJECTED /
// 503 CARE_STAFF_AUTH_NOT_CONFIGURED) is not an expired session and must not
// be rendered as one; only Identity's own 401 means log in again.
async function message(response: Response) {
  if ([400, 413, 415, 422].includes(response.status)) return "Dữ liệu bị từ chối. Tải lại hồ sơ, kiểm tra nội dung, số lượng và hạn mức trước khi gửi mới.";
  let code: string | undefined;
  try { const payload = await response.json(); if (typeof payload?.code === "string") code = payload.code; } catch { /* keep status-only mapping */ }
  if (response.status >= 500 && !code) return "Chưa xác nhận được kết quả. Quyết định có thể đã lưu; thử lại đúng yêu cầu cũ.";
  return careErrorMessage(response.status, code);
}
function money(amount: number, currency: string) { return `${amount.toLocaleString("vi-VN")} ${currency} (đơn vị nhỏ nhất)`; }

export function StaffReturnWorkspace() {
  const [page, setPage] = useState(1); const [status, setStatus] = useState("");
  const [queue, setQueue] = useState<{items: StaffReturnCase[]; total: number}>();
  const [selected, setSelected] = useState(""); const [version, setVersion] = useState(0);
  const [loading, setLoading] = useState(true); const [error, setError] = useState(""); const [locked, setLocked] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void (async () => {
      setLoading(true); setError("");
      try {
        const response = await fetch(`${api}?page=${page}&pageSize=20${status ? "&status=" + status : ""}`, { cache: "no-store", signal: controller.signal });
        if (!response.ok) throw new Error(await message(response));
        const result = await response.json();
        if (!Array.isArray(result.items) || !Number.isSafeInteger(result.total)) throw new Error("Phản hồi danh sách không hợp lệ.");
        if (!controller.signal.aborted) setQueue(result);
      } catch (cause) { if (!controller.signal.aborted) { setQueue(undefined); setError(cause instanceof Error ? cause.message : "Không tải được hồ sơ."); } }
      finally { if (!controller.signal.aborted) setLoading(false); }
    })();
    return () => controller.abort();
  }, [page, status, version]);
  return <main className={styles.workspace}>
    <header><h1>Hồ sơ đổi trả và hoàn tiền</h1><p>Xem xét yêu cầu và ghi quyết định. Đây không phải màn hình thực thi hoàn tiền.</p></header>
    <div className={styles.toolbar}>
      <label>Trạng thái <select value={status} disabled={locked} onChange={event => { setPage(1); setStatus(event.target.value); }}><option value="">Tất cả</option>{returnStatuses.map(value => <option key={value} value={value}>{statusLabels[value]}</option>)}</select></label>
      <button className="admin-secondary-button" disabled={loading || locked} onClick={() => setVersion(value => value + 1)}>Tải lại danh sách</button>
      <span>{queue ? `${queue.total} hồ sơ · trang ${page}` : ""}</span>
    </div>
    {loading && <p role="status">Đang tải hồ sơ…</p>}
    {error && <p role="alert">{error}</p>}
    {!loading && queue && !queue.items.length && <p>Không có hồ sơ phù hợp.</p>}
    {!loading && queue && !!queue.items.length && <div className={styles.scroll}><table><thead><tr><th>Hồ sơ</th><th>Đơn hàng</th><th>Trạng thái</th><th>Phiên bản</th></tr></thead><tbody>{queue.items.map(item => <tr key={item.case_id}><td><button className="admin-secondary-button" disabled={locked} aria-pressed={selected === item.case_id} onClick={() => setSelected(item.case_id)}>{item.case_number}</button></td><td>{item.order_number || displayReference(item.order_id)}</td><td>{statusLabels[item.status] ?? item.status}</td><td>{item.revision}</td></tr>)}</tbody></table></div>}
    <div className={styles.toolbar}><button className="admin-secondary-button" disabled={page <= 1 || loading || locked} onClick={() => setPage(value => value - 1)}>Trang trước</button><button className="admin-secondary-button" disabled={!queue || page * 20 >= queue.total || loading || locked} onClick={() => setPage(value => value + 1)}>Trang sau</button></div>
    {selected ? <div className="admin-modal-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget && !locked) setSelected(""); }}><section className="admin-modal wide" role="dialog" aria-modal="true" aria-label="Chi tiết hồ sơ đổi trả"><header><div><h2>Chi tiết hồ sơ đổi trả</h2></div><button type="button" className="admin-secondary-button" disabled={locked} onClick={() => setSelected("")} aria-label="Đóng popup">×</button></header><CaseDetail key={selected} caseId={selected} onLock={setLocked} onChanged={() => setVersion(value => value + 1)} /></section></div> : <p>Chọn một hồ sơ để xem chi tiết và thao tác trong popup.</p>}
  </main>;
}

function CaseDetail({ caseId, onLock, onChanged }: {caseId: string; onLock: (value: boolean) => void; onChanged: () => void}) {
  const [detail, setDetail] = useState<StaffReturnCase>(); const [error, setError] = useState(""); const [version, setVersion] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    void (async () => {
      setDetail(undefined); setError("");
      try {
        const response = await fetch(`${api}/${caseId}`, { cache: "no-store", signal: controller.signal });
        if (!response.ok) throw new Error(await message(response));
        const result = await response.json();
        if (result.case_id !== caseId || !Array.isArray(result.lines) || !Array.isArray(result.supplements) || !Number.isSafeInteger(result.revision)) throw new Error("Phản hồi hồ sơ không hợp lệ.");
        if (!controller.signal.aborted) setDetail(result);
      } catch (cause) { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : "Không tải được chi tiết."); }
    })();
    return () => controller.abort();
  }, [caseId, version]);
  if (error) return <section role="alert"><p>{error}</p><button className="admin-secondary-button" onClick={() => setVersion(value => value + 1)}>Tải lại chi tiết</button></section>;
  if (!detail) return <p role="status">Đang tải chi tiết…</p>;
  return <ReturnEditor key={`${detail.case_id}:${detail.revision}`} detail={detail} onLock={onLock} onReload={() => setVersion(value => value + 1)} onSaved={value => { setDetail(value); onChanged(); }} />;
}

export function ReturnEditor({ detail, onLock, onReload, onSaved }: {detail: StaffReturnCase; onLock: (value: boolean) => void; onReload: () => void; onSaved: (value: StaffReturnCase) => void}) {
  const { hasPermission } = useEmployeeSession();
  const exchange = detail.requested_resolution === "EXCHANGE_SAME_SKU";
  const [note, setNote] = useState(""); const [reason, setReason] = useState(""); const [required, setRequired] = useState(true); const [confirmed, setConfirmed] = useState(false);
  const [lines, setLines] = useState<DecisionDraftLine[]>(detail.lines.map(line => ({return_case_line_id: line.case_line_id, approved_quantity: 0, approved_amount_minor: 0, reason_code: ""})));
  const [pending, setPending] = useState<PendingAction>(); const [busy, setBusy] = useState(false); const [error, setError] = useState(""); const [stale, setStale] = useState(false);
  const [retryWait, setRetryWait] = useState(0);
  const inFlight = useRef(false);
  useEffect(() => {
    if (retryWait <= 0) return;
    const timer = setTimeout(() => setRetryWait(value => value - 1), 1000);
    return () => clearTimeout(timer);
  }, [retryWait]);
  useEffect(() => {
    if (!pending) return;
    const prevent = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", prevent); return () => window.removeEventListener("beforeunload", prevent);
  }, [pending]);
  const review = hasPermission("RETURN_CASE_REVIEW"); const decide = hasPermission("RETURN_CASE_DECIDE");
  async function send(action?: ReturnAction["action"]) {
    if (inFlight.current || stale || retryWait > 0) return;
    let request = pending;
    try {
      if (!request) {
        if (!action || (action === "DECIDE" || action === "CLOSE_REJECTED") && !confirmed) throw new Error("Vui lòng xác nhận đã kiểm tra trước khi ghi quyết định hoặc đóng hồ sơ.");
        request = prepareAction(buildAction(detail, action, note, reason, required, lines));
      }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Kiểm tra dữ liệu."); return; }
    inFlight.current = true;
    setPending(request); onLock(true); setBusy(true); setError("");
    try {
      const response = await fetch(`${api}/${detail.case_id}/actions`, { method: "POST", headers: {"Content-Type": "application/json", "Idempotency-Key": request.key}, body: request.body, cache: "no-store", signal: AbortSignal.timeout(15000) });
      if (!response.ok) {
        const retry = response.headers.get("retry-after");
        if (retry && /^[0-9]{1,6}$/u.test(retry)) setRetryWait(Number(retry));
        if ([400, 409, 413, 415, 422].includes(response.status)) { setPending(undefined); onLock(false); setStale(true); }
        throw new Error(await message(response));
      }
      const value = await response.json();
      if (value.case_id !== detail.case_id || !Number.isSafeInteger(value.revision) || !Array.isArray(value.lines) || !Array.isArray(value.supplements)) throw new Error("Phản hồi chưa xác minh. Thử lại đúng yêu cầu cũ.");
      setPending(undefined); onLock(false); onSaved(value);
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Mất kết nối. Thử lại đúng yêu cầu cũ."); }
    finally { inFlight.current = false; setBusy(false); }
  }
  function update(index: number, field: "approved_quantity" | "approved_amount_minor", value: string) {
    setConfirmed(false); setLines(current => current.map((line, i) => i === index ? {...line, [field]: value === "" ? NaN : Number(value)} : line));
  }
  return <section className={styles.detail}>
    <h2>{detail.case_number} · {statusLabels[detail.status] ?? detail.status}</h2>
    <p>Đơn {detail.order_number || detail.order_id}</p>
    <ReturnShipment key={`${detail.case_id}:${detail.revision}:${detail.reverse_shipment_id}`} caseId={detail.case_id} shipmentId={detail.reverse_shipment_id} />
    {exchange && <p><strong>Đổi hàng cùng mã hàng</strong> · {exchangeProgress(detail)}</p>}
    <p>Lý do khách: {detail.reason_code} — {detail.customer_note || "Không có ghi chú."}</p>
    {hasPermission("RETURN_EVIDENCE_VIEW") ? <ReturnEvidence caseId={detail.case_id} fileIds={detail.evidence_file_ids ?? []} /> : <p>Bằng chứng: {detail.evidence_file_ids?.length ?? 0} tệp. Cần quyền xem bằng chứng đổi trả để mở; không dùng URL do khách cung cấp.</p>}
    {detail.supplements.map(item => <blockquote key={item.messageId}><p>{item.message}</p><small>{item.occurredAt} · {item.fileIds.length} tệp bổ sung</small></blockquote>)}
    <div className={styles.scroll}><table><thead><tr><th>Sản phẩm</th><th>Yêu cầu</th><th>Hạn mức / đơn vị</th><th>Hạn mức dòng</th></tr></thead><tbody>{detail.lines.map(line => <tr key={line.case_line_id}><td>{line.product_name}<br />{line.sku}</td><td>{line.requested_quantity} / đã mua {line.purchased_quantity}</td><td>{money(line.refundable_unit_ceiling_minor, line.currency)}</td><td>{money(line.refundable_ceiling_minor, line.currency)}</td></tr>)}</tbody></table></div>
    {detail.decision && <aside><h3>Quyết định đã ghi</h3><p>{statusLabels[detail.decision.outcome] ?? detail.decision.outcome} — {detail.decision.reason}</p><p>{!exchange && <>Hạn mức được duyệt: {money(detail.decision.approved_total_minor, detail.decision.currency)}.</>} {detail.decision.return_required ? "Yêu cầu trả hàng." : "Không yêu cầu trả hàng."}</p><p>Chuyến lấy hàng hoàn: {detail.reverse_shipment_id || "Chưa có mã liên kết."}</p><strong>Không đồng nghĩa với đã nhận hàng hoặc đã hoàn tiền.</strong></aside>}
    {(detail.status === "REQUESTED" && review || detail.status === "REVIEWING" && (review || decide) || detail.status === "REJECTED" && review) && <fieldset disabled={busy || !!pending || stale}>
      <legend>Xem xét hồ sơ</legend>
      <label>Nội dung / lý do xử lý (bắt buộc)<textarea value={note} onChange={event => { setNote(event.target.value); setConfirmed(false); }} rows={3} /></label>
      {detail.status === "REQUESTED" && review && <button className="admin-primary-button" onClick={() => void send("START_REVIEW")}>Bắt đầu duyệt</button>}
      {detail.status === "REVIEWING" && review && <button className="admin-primary-button" onClick={() => void send("REQUEST_INFORMATION")}>Yêu cầu khách bổ sung</button>}
      {detail.status === "REJECTED" && review && <>
        <p>Chỉ đóng hồ sơ đã từ chối. Không xác nhận hoàn tiền hoặc nhận hàng hoàn. Đơn hàng chỉ bỏ chặn sau khi xác minh sự kiện và không còn hồ sơ khác đang mở.</p>
        <label><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} /> Tôi đã kiểm tra quyết định từ chối và xác nhận đóng hồ sơ.</label>
        <button className="admin-primary-button" disabled={!confirmed} onClick={() => void send("CLOSE_REJECTED")}>Đóng hồ sơ đã từ chối</button>
      </>}
      {detail.status === "REVIEWING" && decide && <>
        <h3>Quyết định theo từng dòng</h3><p>Mặc định số lượng và số tiền duyệt bằng 0 (từ chối toàn bộ, không yêu cầu trả hàng). Kiểm tra toàn bộ dòng; dùng đơn vị tiền nhỏ nhất, không nhập số thập phân.</p>
        <label>Mã lý do quyết định<input value={reason} onChange={event => { setReason(event.target.value); setConfirmed(false); }} /></label>
        <label><input type="checkbox" checked={required} onChange={event => { setRequired(event.target.checked); setConfirmed(false); }} disabled={exchange || !hasPermission("RETURN_CASE_REFUND_WITHOUT_RETURN")} /> Yêu cầu trả hàng khi có số lượng được duyệt</label>
        {exchange && <small>Phải thu hồi hàng cũ. Không hoàn tiền cho đơn đổi.</small>}
        {!exchange && !hasPermission("RETURN_CASE_REFUND_WITHOUT_RETURN") && <small>Miễn trả hàng cần quyền ngoại lệ riêng; không tự cấp theo vai trò quản trị.</small>}
        {lines.map((line, index) => <div className={styles.line} key={line.return_case_line_id}><strong>{detail.lines[index].product_name}</strong><label>Số lượng duyệt<input type="number" min={0} max={detail.lines[index].requested_quantity} step={1} value={Number.isNaN(line.approved_quantity) ? "" : line.approved_quantity} onChange={event => update(index, "approved_quantity", event.target.value)} /></label>{!exchange && <label>Số tiền duyệt<input type="number" min={0} step={1} value={Number.isNaN(line.approved_amount_minor) ? "" : line.approved_amount_minor} onChange={event => update(index, "approved_amount_minor", event.target.value)} /></label>}<label>Lý do dòng<input value={line.reason_code} onChange={event => { setConfirmed(false); setLines(current => current.map((item, i) => i === index ? {...item, reason_code: event.target.value} : item)); }} /></label></div>)}
        <label><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} /> Tôi đã kiểm tra mọi dòng, hạn mức và yêu cầu trả hàng; thao tác này không thực thi hoàn tiền.</label>
        <button className="admin-primary-button" disabled={!confirmed} onClick={() => void send("DECIDE")}>Ghi quyết định</button>
      </>}
    </fieldset>}
    {error && <p role="alert">{error}</p>}
    {pending && <aside role="status"><p>Giữ nguyên trang này: yêu cầu có thể đã được lưu. Mọi trường đã khóa để tránh tạo quyết định khác.</p><p>Mã chống gửi trùng: <code>{pending.key}</code></p><button className="admin-primary-button" disabled={busy || retryWait > 0} onClick={() => void send()}>{busy ? "Đang xử lý…" : retryWait > 0 ? `Chờ ${retryWait} giây` : "Thử lại đúng yêu cầu cũ"}</button></aside>}
    {!pending && <button className="admin-secondary-button" disabled={busy} onClick={onReload}>Tải lại chi tiết trước thao tác mới</button>}
  </section>;
}
