"use client";

import { FilePicker } from "@/components/file-picker";

import Link from "next/link";
import { StoreContact } from "@/components/layout/site-footer";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { orderHint, ticketUrl } from "@/lib/support/order-help";
import { TicketAttachmentJob } from "./attachment-job";

interface Message { id: string; content: string; sender_type: string; created_at: string; file_ids: string[] }
interface Ticket { id: string; code: string; subject: string; category: string; status: string; order_id?: string; first_response_due_at: string; messages?: Message[]; updated_at: string }
interface Page { data: Ticket[]; meta: { next_cursor: string | null } }
interface Attachment { job: TicketAttachmentJob; id?: string; error?: string }
async function api<T>(path: string, body?: object, key?: string): Promise<T> {
  const response = await fetch(`/api/support/${path}`, { method: body ? "POST" : "GET", credentials: "include", cache: "no-store", headers: body ? { "Content-Type": "application/json", "Idempotency-Key": key! } : undefined, body: body ? JSON.stringify(body) : undefined });
  const payload = await response.json();
  if (!response.ok) throw new Error(`${response.status}: ${payload.message ?? payload.error?.message ?? "Không thể xử lý Ticket"} (${payload.code ?? payload.error?.code ?? "ERROR"})`);
  return payload;
}

export function CustomerTicketWorkspace({ ticketId, create = false, initialOrderId = "", refund = false }: {
  ticketId?: string; create?: boolean; initialOrderId?: string; refund?: boolean;
}) {
  const router = useRouter();
  const [page, setPage] = useState<Page | null>(null); const [detail, setDetail] = useState<Ticket | null>(null);
  const [loading, setLoading] = useState(true); const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  const [subject, setSubject] = useState(""); const [category, setCategory] = useState<string>(refund ? "RETURN_REFUND" : initialOrderId ? "ORDER" : "OTHER"); const [message, setMessage] = useState(""); const [order, setOrder] = useState(initialOrderId); const [reply, setReply] = useState("");
  const [files, setFiles] = useState<Attachment[]>([]);
  const uploadLock = useRef(false);
  const uploadController = useRef<AbortController | null>(null);
  useEffect(() => () => uploadController.current?.abort(), []);
  const pending = useRef<{ fingerprint: string; key: string } | null>(null);
  const load = useCallback(async () => {
    setLoading(true); setError("");
    try { if (ticketId) setDetail((await api<{ data: Ticket }>(`tickets/${encodeURIComponent(ticketId)}`)).data); else setPage(await api<Page>("tickets")); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Không tải được Ticket."); } finally { setLoading(false); }
  }, [ticketId]);
  useEffect(() => { void Promise.resolve().then(load); }, [load]);

  async function send(event: React.FormEvent, isReply: boolean) {
    event.preventDefault(); if (busy || uploadLock.current) return;
    if (!isReply && order.trim() && !orderHint(order.trim())) {
      setError("ID đơn hàng không hợp lệ. Mở yêu cầu từ chi tiết đơn hoặc xóa ID để gửi câu hỏi chung.");
      return;
    }
    if (files.some(file => !file.id)) { setError("Còn tệp chưa xác minh; hãy tiếp tục xác minh hoặc bỏ tệp trước khi gửi."); return; }
    setBusy(true); setError("");
    const body = isReply ? { content: reply.trim(), file_ids: files.map(file => file.id!) } : { subject: subject.trim(), category, message: message.trim(), ...(order.trim() ? { order_id: order.trim() } : {}), file_ids: files.map(file => file.id!) };
    const path = isReply ? `tickets/${detail!.id}/messages` : "tickets";
    const fingerprint = JSON.stringify([path, body]); if (pending.current?.fingerprint !== fingerprint) pending.current = { fingerprint, key: crypto.randomUUID() };
    try {
      const result = await api<{ data: Ticket }>(path, body, pending.current.key);
      pending.current = null; setFiles([]);
      if (!isReply) router.push(`/support/tickets/${result.data.id}`);
      else { setReply(""); setDetail((await api<{ data: Ticket }>(`tickets/${detail!.id}`)).data); }
    } catch (cause) { setError(cause instanceof Error ? cause.message : "Không gửi được yêu cầu."); } finally { setBusy(false); }
  }
  async function upload(incoming: FileList | null) {
    if (!incoming || busy || uploadLock.current) return; uploadLock.current = true; setBusy(true); setError("");
    const controller = new AbortController(); uploadController.current = controller;
    const accepted = [...files];
    try {
      for (const file of Array.from(incoming)) {
        if (accepted.length >= 5) throw new Error("Chỉ được đính kèm tối đa 5 tệp.");
        const entry: Attachment = { job: new TicketAttachmentJob(file, fetch, () => crypto.randomUUID(), window.location.origin) };
        accepted.push(entry); setFiles([...accepted]); // retain the job before any uncertain request
        try { accepted[accepted.length - 1] = { ...entry, id: await entry.job.run(controller.signal) }; }
        catch (cause) { accepted[accepted.length - 1] = { ...entry, error: cause instanceof Error ? cause.message : "Tệp chưa xác minh." }; break; }
        finally { if (!controller.signal.aborted) setFiles([...accepted]); }
      }
    } catch (cause) { if (!controller.signal.aborted) setError(cause instanceof Error ? cause.message : "Không tải được tệp."); } finally { uploadLock.current = false; setBusy(false); }
  }
  async function retryAttachment(entry: Attachment) {
    if (busy || uploadLock.current || entry.id || entry.job.isBlocked) return;
    uploadLock.current = true; setBusy(true); setError("");
    const controller = new AbortController(); uploadController.current = controller;
    try { const id = await entry.job.run(controller.signal); if (!controller.signal.aborted) setFiles(current => current.map(item => item.job === entry.job ? { ...item, id, error: undefined } : item)); }
    catch (cause) { if (!controller.signal.aborted) setFiles(current => current.map(item => item.job === entry.job ? { ...item, error: cause instanceof Error ? cause.message : "Tệp chưa xác minh." } : item)); }
    finally { uploadLock.current = false; if (!controller.signal.aborted) setBusy(false); }
  }
  async function openFile(id: string) {
    setError(""); try { const result = (await api<{ data: { access_url: string } }>(`media/${id}/access`)).data; const url = new URL(result.access_url); if (!["https:", "http:"].includes(url.protocol)) throw new Error("URL tệp không hợp lệ"); window.open(url, "_blank", "noopener,noreferrer"); } catch (cause) { setError(cause instanceof Error ? cause.message : "Không mở được tệp."); }
  }
  const returnUrl = create ? ticketUrl(order.trim(), category === "RETURN_REFUND") : ticketId ? `/support/tickets/${encodeURIComponent(ticketId)}` : "/support/tickets";
  if (error.startsWith("401:")) {
    return <main className="support-page" id="main-content">
      <section className="return-state">
        <h1>Đăng nhập để tiếp tục</h1>
        <p>Đăng nhập để gửi yêu cầu và theo dõi phản hồi, hoặc liên hệ trực tiếp với cửa hàng.</p>
        <StoreContact />
        <Link className="primary-link" href={`/login?returnUrl=${encodeURIComponent(returnUrl)}`}>Đăng nhập</Link>
      </section>
    </main>;
  }
  const unverified = files.some(file => !file.id);
  const attachmentInput = <div><label className="support-field">Tệp bằng chứng (ảnh/PDF, tối đa 5 tệp × 10 MiB)<FilePicker accept="image/jpeg,image/png,image/webp,application/pdf" multiple disabled={busy} ariaLabel="Tệp bằng chứng" onChange={event => { void upload(event.target.files); event.target.value = ""; }} /></label>
    <ul className="care-files">{files.map(file => (
      <li key={file.job.localID}>
        {file.job.file.name} — {file.id ? "Đã xác minh READY/CLEAN" : file.job.isBlocked ? "Đã chặn" : "Chưa xác minh, chưa thể đính kèm"}
        {file.error ? <p role="alert">{file.error}</p> : null}
        {!file.id && !file.job.isBlocked ? (
          <button className="secondary-button" type="button" disabled={busy} onClick={() => void retryAttachment(file)}>Tiếp tục xác minh tệp</button>
        ) : null}
        <button className="secondary-button" type="button" disabled={busy} onClick={() => setFiles(current => current.filter(item => item !== file))}>Bỏ tệp</button>
      </li>
    ))}</ul>
  </div>;
  return <main className="support-page care-page">
    <nav className="detail-breadcrumbs"><Link href="/">Trang chủ</Link><span>›</span><strong>Hỗ trợ khách hàng</strong></nav>
    <header className="support-hero"><span className="eyebrow">Chăm sóc khách hàng</span><h1>{detail ? `Ticket ${detail.code}` : create ? "Gửi yêu cầu hỗ trợ" : "Ticket của tôi"}</h1><p>Hỗ trợ khách hàng đã đăng ký. Trao đổi trong ứng dụng; thời hạn mục tiêu được ghi trên từng Ticket.</p><nav className="care-links"><Link href="/support/tickets">Ticket của tôi</Link><Link href="/support/request">Tạo Ticket</Link><button type="button" disabled={loading || busy} onClick={() => void load()}>Làm mới</button></nav></header>
    {error ? <p className="status-notice error" role="alert">{error}</p> : null}{loading ? <p role="status">Đang tải…</p> : null}
    {create && !loading && page && !error.startsWith("403:") ? <form className="support-card care-form" onSubmit={event => void send(event, false)}>
      <label className="support-field">Tiêu đề<input required minLength={3} maxLength={200} value={subject} disabled={busy} onChange={event => setSubject(event.target.value)} /></label>
      <label className="support-field">Chủ đề<select value={category} disabled={busy} onChange={event => setCategory(event.target.value)}>{Object.entries({
        ORDER: "Đơn hàng", PAYMENT: "Thanh toán", SHIPPING: "Vận chuyển", PRODUCT_QUALITY: "Chất lượng sản phẩm",
        RETURN_REFUND: "Đổi trả và hoàn tiền", ACCOUNT: "Tài khoản", OTHER: "Khác",
      }).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
      {category === "RETURN_REFUND" && <p className="care-hint">Đây là câu hỏi cho bộ phận hỗ trợ. Gửi ticket chưa tạo yêu cầu trả hàng hoặc hoàn tiền.</p>}
      <label className="support-field">ID đơn hàng liên quan (không bắt buộc)<input value={order} disabled={busy} onChange={event => setOrder(event.target.value.toLowerCase())} placeholder="Mở từ chi tiết đơn để điền tự động" /></label>
      <label className="support-field">Nội dung<textarea required maxLength={10000} value={message} disabled={busy} onChange={event => setMessage(event.target.value)} /></label>{attachmentInput}<button className="primary-button" disabled={busy || unverified || !subject.trim() || !message.trim()}>{busy ? "Đang xử lý…" : "Gửi Ticket"}</button>
    </form> : null}
    {!create && page ? <section className="support-card care-form"><ul>{page.data.map(item => <li key={item.id}><Link href={`/support/tickets/${item.id}`}>{item.code} — {item.subject}</Link> · {item.status}</li>)}</ul>{!page.data.length ? <p>Chưa có Ticket.</p> : null}<button className="secondary-button" type="button" disabled={!page.meta.next_cursor || busy} onClick={async () => { setBusy(true); try { setPage(await api<Page>("tickets?cursor=" + encodeURIComponent(page.meta.next_cursor!))); } catch (cause) { setError(cause instanceof Error ? cause.message : "Không tải được trang."); } finally { setBusy(false); } }}>Trang tiếp theo</button></section> : null}
    {detail ? <section className="support-card"><h2>{detail.subject}</h2><p>Trạng thái: {detail.status} · Hạn phản hồi: {new Date(detail.first_response_due_at).toLocaleString("vi-VN")}</p>{detail.order_id ? <p><Link href={`/orders/${encodeURIComponent(detail.order_id)}`}>Xem đơn hàng liên quan</Link></p> : null}<ol>{detail.messages?.map(item => <li key={item.id}><strong>{item.sender_type === "STAFF" ? "Chăm sóc khách hàng" : "Bạn"}</strong><p>{item.content}</p><small>{new Date(item.created_at).toLocaleString("vi-VN")}</small>{item.file_ids.map(id => <button key={id} type="button" onClick={() => void openFile(id)}>Xem tệp</button>)}</li>)}</ol>
      {detail.status !== "CLOSED" ? <form onSubmit={event => void send(event, true)}><label className="support-field">Phản hồi<textarea required maxLength={10000} value={reply} disabled={busy} onChange={event => setReply(event.target.value)} /></label>{attachmentInput}<button className="primary-button" disabled={busy || unverified || !reply.trim()}>{busy ? "Đang gửi…" : "Gửi phản hồi"}</button></form> : <p>Ticket đã đóng. Bạn có thể tạo yêu cầu mới.</p>}
    </section> : null}
  </main>;
}
