"use client";

import { FilePicker } from "@/components/file-picker";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { exchangeProgress, refundProgress, supplementBody, statusLabels, type CareReturnCase } from "./model";

async function api<T>(path: string, body?: object, key?: string): Promise<T> {
  const response = await fetch(`/api/care-returns/${path}`, { method: body ? "POST" : "GET", credentials: "include", cache: "no-store", headers: body ? { "Content-Type": "application/json", "Idempotency-Key": key! } : undefined, body: body ? JSON.stringify(body) : undefined });
  const payload = await response.json();
  if (!response.ok) throw new Error(`${response.status}: ${payload.message ?? payload.error?.message ?? "Không thể xử lý hồ sơ"} (${payload.code ?? payload.error?.code ?? "ERROR"})`);
  return payload;
}
export function CustomerReturnWorkspace({ caseId }: { caseId?: string }) {
  const [detail, setDetail] = useState<CareReturnCase | null>(null);
  const [items, setItems] = useState<CareReturnCase[]>([]); const [total, setTotal] = useState(0); const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true); const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  const [message, setMessage] = useState(""); const [files, setFiles] = useState<Array<{ id: string; name: string }>>([]);
  const pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try {
      if (caseId) setDetail(await api<CareReturnCase>(`returns/${encodeURIComponent(caseId)}`));
      else { const result = await api<{ items: CareReturnCase[]; total: number }>(`returns?page=${page}&pageSize=20`); setItems(result.items); setTotal(result.total); }
    } catch (cause) { setDetail(null); setItems([]); setError(cause instanceof Error ? cause.message : "Không tải được hồ sơ."); } finally { setLoading(false); }
  }, [caseId, page]);
  useEffect(() => { void Promise.resolve().then(load); }, [load]);
  const confirmation = useRef<{ id: string; key: string } | null>(null);
  async function confirmReplacement() {
    if (!detail || detail.exchange_status !== "QA_DISPATCHED" || busy) return;
    setBusy(true);
    try {
      if (confirmation.current?.id !== detail.case_id) confirmation.current = { id: detail.case_id, key: crypto.randomUUID() };
      await api(`returns/${detail.case_id}/replacement-confirmation`, { action: "CONFIRM" }, confirmation.current.key);
      await load();
    } catch { setError("Chưa xác nhận được. Hãy tải lại hồ sơ để đối chiếu."); }
    finally { setBusy(false); }
  }
  async function send(event: React.FormEvent) {
    event.preventDefault(); if (!detail || busy) return; setBusy(true); setError("");
    try {
      const body = supplementBody(detail, message, files.map(file => file.id));
      const fingerprint = JSON.stringify([detail.case_id, body]);
      if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
      await api(`returns/${detail.case_id}/supplements`, body, pending.current.key);
      pending.current = null; setMessage(""); setFiles([]); await load();
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không gửi được bổ sung."); } finally { setBusy(false); }
  }
  async function upload(incoming: FileList | null) {
    if (!incoming || !detail || busy) return; setBusy(true); setError(""); const accepted = [...files];
    try {
      for (const file of Array.from(incoming)) {
        if (accepted.length + (detail.evidence_file_ids?.length ?? 0) >= 6) throw new Error("Hồ sơ có tối đa 6 tệp bằng chứng.");
        if (!["image/jpeg", "image/png", "image/webp"].includes(file.type) || file.size < 1 || file.size > 10485760) throw new Error("Chọn ảnh JPEG/PNG/WebP không quá 10 MiB.");
        const digest = await crypto.subtle.digest("SHA-256", await file.arrayBuffer());
        const checksum = Array.from(new Uint8Array(digest)).map(value => value.toString(16).padStart(2, "0")).join("");
        const session = (await api<{ data: { file_id: string; upload_url: string; method: string; required_headers: Record<string, string> } }>("media/upload-sessions", { purpose: "RETURN_EVIDENCE", filename: file.name, mime_type: file.type, size_bytes: file.size, checksum_sha256: checksum }, crypto.randomUUID())).data;
        const target = new URL(session.upload_url); if (!["http:", "https:"].includes(target.protocol) || target.username || target.password) throw new Error("URL tải lên không hợp lệ.");
        const stored = await fetch(target, { method: session.method, headers: session.required_headers, body: file, credentials: "omit", redirect: "error" });
        if (!stored.ok) throw new Error("Tải ảnh thất bại; ảnh chưa được gắn vào hồ sơ.");
        const verified = (await api<{ data: { status: string; scan_status: string } }>(`media/upload-sessions/${session.file_id}/complete`, {}, crypto.randomUUID())).data;
        if (verified.status !== "READY" || verified.scan_status !== "CLEAN") throw new Error("Ảnh chưa được xác minh an toàn.");
        accepted.push({ id: session.file_id, name: file.name }); setFiles([...accepted]);
      }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không tải được ảnh."); } finally { setBusy(false); }
  }
  async function openFile(id: string) {
    try {
      const { data } = await api<{ data: { access_url: string } }>(`media/${id}/access`);
      const target = new URL(data.access_url); if (!["https:", "http:"].includes(target.protocol)) throw new Error("URL không hợp lệ.");
      window.open(target, "_blank", "noopener,noreferrer");
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không mở được tệp."); }
  }
  return <main className="support-page">
    <h1>{detail ? `Hồ sơ ${detail.case_number}` : "Hồ sơ trả hàng của tôi"}</h1>
    <p>Theo dõi kết quả xét duyệt và tiến độ hoàn tiền. Chọn Tải lại để xem thông tin mới nhất.</p>
    <nav><Link href="/care/returns">Hồ sơ của tôi</Link> · <Link href="/support/request">Hỗ trợ khách hàng</Link></nav>
    <button type="button" disabled={busy || loading} onClick={() => void load()}>Tải lại</button>
    {error && <p role="alert">{error} Nếu gặp 401, hãy đăng nhập lại; 409 yêu cầu tải lại hồ sơ trước khi thao tác.</p>}
    {loading && <p role="status">Đang tải hồ sơ…</p>}
    {!loading && !caseId && !error && <><p>{total} hồ sơ</p>{!items.length && <p>Chưa có hồ sơ trả hàng.</p>}<ul>{items.map(item => <li key={item.case_id}><Link href={`/care/returns/${item.case_id}`}>{item.case_number}</Link> — {statusLabels[item.status] ?? item.status}{exchangeProgress(item) && <p>{exchangeProgress(item)}</p>}{item.refund && <p>{refundProgress(item.refund)}</p>}</li>)}</ul><button disabled={busy || page <= 1} onClick={() => setPage(value => value - 1)}>Trang trước</button><span> Trang {page} </span><button disabled={busy || page >= 9999 || page * 20 >= total} onClick={() => setPage(value => value + 1)}>Trang sau</button></>}
    {!loading && !error && detail && <>
      <h2>{statusLabels[detail.status] ?? detail.status}</h2>
      <p><Link href={`/orders/${encodeURIComponent(detail.order_id)}`}>Xem đơn hàng liên quan</Link></p>
      {exchangeProgress(detail) && <section aria-label="Tiến độ đổi hàng"><h3>Đổi hàng</h3><p role="status">{exchangeProgress(detail)}</p>
        {detail.exchange_status === "QA_DISPATCHED" && <button disabled={busy} onClick={() => void confirmReplacement()}>Xác nhận đã nhận hàng thay thế</button>}
      </section>}{detail.refund && <section aria-label="Tiến độ hoàn tiền"><h3>Hoàn tiền</h3><p role="status">{refundProgress(detail.refund)}</p></section>}<p>{detail.customer_note}</p>
      <ul>{detail.lines.map(line => <li key={line.case_line_id}>{line.product_name}: {line.requested_quantity}</li>)}</ul>
      <h2>Bằng chứng đã gửi</h2><ul>{(detail.evidence_file_ids ?? []).map(id => <li key={id}><button type="button" onClick={() => void openFile(id)}>Mở tệp {id.slice(0, 8)}</button></li>)}</ul>
      <h2>Lịch sử bổ sung</h2>{!detail.supplements.length && <p>Chưa có thông tin bổ sung.</p>}<ul>{detail.supplements.map(item => <li key={item.messageId}><time>{item.occurredAt}</time><p>{item.message || "Đã bổ sung bằng chứng"}</p></li>)}</ul>
      {detail.status === "NEEDS_INFORMATION" && <form onSubmit={event => void send(event)}><h2>Bổ sung theo yêu cầu</h2><label>Nội dung<textarea value={message} maxLength={2000} disabled={busy} onChange={event => setMessage(event.target.value)} /></label><label>Ảnh bằng chứng<FilePicker multiple accept="image/jpeg,image/png,image/webp" disabled={busy} ariaLabel="Ảnh bằng chứng" onChange={event => { void upload(event.target.files); event.target.value = ""; }} /></label><ul>{files.map(file => <li key={file.id}>{file.name} <button type="button" disabled={busy} onClick={() => setFiles(current => current.filter(item => item.id !== file.id))}>Bỏ</button></li>)}</ul><button disabled={busy || !message.trim() && !files.length}>Gửi bổ sung</button></form>}
    </>}
  </main>;
}
