"use client";

import { FilePicker } from "@/components/file-picker";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { ChangeEvent, FormEvent, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { SupportAttachmentMetadata, SupportContext, SupportPriority, SupportSubjectCode } from "@/lib/support/types";
import { SupportApiError } from "@/lib/support/types";
import { MediaUploadError } from "@/lib/media/types";
import { uploadAttachmentFiles } from "@/lib/media/upload";
import { supportService } from "@/services/support-service";


export function SupportRequestFlow() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const scenario = searchParams.get("mockScenario") ?? undefined;
  const [context, setContext] = useState<SupportContext | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [loadStatus, setLoadStatus] = useState<number>();
  const [subject, setSubject] = useState<SupportSubjectCode | "">("");
  const [title, setTitle] = useState("");
  const [message, setMessage] = useState("");
  const [priority, setPriority] = useState<SupportPriority>("IMPORTANT");
  const [linkedOrderId, setLinkedOrderId] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [phone, setPhone] = useState("");
  const [attachments, setAttachments] = useState<SupportAttachmentMetadata[]>([]);
  const [attachmentFiles, setAttachmentFiles] = useState<Record<string, File>>({});
  const [uploadProgress, setUploadProgress] = useState<Record<string, number>>({});
  const [fileError, setFileError] = useState("");
  const [submitError, setSubmitError] = useState("");
  const [existingTicketId, setExistingTicketId] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const loadSequence = useRef(0);
  const pendingCreate = useRef<{ fingerprint: string; key: string } | null>(null);

  const load = useCallback(async () => {
    const sequence = ++loadSequence.current;
    setLoading(true); setLoadError(""); setLoadStatus(undefined);
    try {
      const next = await supportService.context(scenario);
      if (sequence !== loadSequence.current) return;
      setContext(next);
      if (next.subjects.length) setSubject(next.subjects[0].code);
      setPriority(next.priorities.find(item => item.code === "IMPORTANT")?.code ?? next.priorities[0]?.code ?? "NORMAL");
    } catch (cause) {
      if (sequence !== loadSequence.current) return;
      setContext(null);
      setLoadError(cause instanceof SupportApiError ? cause.message : "Không thể tải thông tin hỗ trợ.");
      setLoadStatus(cause instanceof SupportApiError ? cause.status : undefined);
    }
    finally { if (sequence === loadSequence.current) setLoading(false); }
  }, [scenario]);

  useEffect(() => { const sequence = loadSequence; let active = true; void Promise.resolve().then(() => { if (active) void load(); }); return () => { active = false; sequence.current++; }; }, [load]);
  const selectedOrder = useMemo(() => context?.linkableOrders.find((order) => order.orderId === linkedOrderId), [context, linkedOrderId]);

  function chooseFiles(event: ChangeEvent<HTMLInputElement>) {
    if (!context) return;
    const incoming = [...(event.target.files ?? [])];
    const next: SupportAttachmentMetadata[] = [];
    const acceptedFiles: Record<string, File> = {};
    const messages: string[] = [];
    for (const file of incoming) {
      if (!context.attachmentPolicy.allowedMediaTypes.includes(file.type as SupportAttachmentMetadata["mediaType"])) { messages.push(`${file.name}: loại tệp không hỗ trợ.`); continue; }
      if (file.size > context.attachmentPolicy.maxBytesPerFile) { messages.push(`${file.name}: vượt 10 MiB.`); continue; }
      const clientReference = `attachment-${globalThis.crypto.randomUUID()}`;
      next.push({ clientReference, fileName: file.name, mediaType: file.type as SupportAttachmentMetadata["mediaType"], sizeBytes: file.size });
      acceptedFiles[clientReference] = file;
    }
    const kept = [...attachments, ...next].slice(0, context.attachmentPolicy.maxFiles);
    setAttachments(kept);
    setAttachmentFiles((current) => {
      const updated = { ...current };
      for (const [reference, file] of Object.entries(acceptedFiles)) {
        if (kept.some((item) => item.clientReference === reference)) updated[reference] = file;
      }
      return updated;
    });
    if (attachments.length + next.length > context.attachmentPolicy.maxFiles) messages.push(`Chỉ giữ tối đa ${context.attachmentPolicy.maxFiles} tệp.`);
    setFileError(messages.join(" "));
    event.target.value = "";
  }

  function removeAttachment(clientReference: string) {
    setAttachments((current) => current.filter((item) => item.clientReference !== clientReference));
    setAttachmentFiles((current) => {
      const updated = { ...current };
      delete updated[clientReference];
      return updated;
    });
    setUploadProgress((current) => {
      const updated = { ...current };
      delete updated[clientReference];
      return updated;
    });
  }

  async function submit(event: FormEvent) {
    event.preventDefault(); setSubmitError(""); setExistingTicketId("");
    if (submitting) return;
    if (!context || !subject || !context.priorities.some(item => item.code === priority)) { setSubmitError("Hãy chọn chủ đề và mức độ ưu tiên cần hỗ trợ."); return; }
    if (title.trim().length < 5) { setSubmitError("Tiêu đề cần ít nhất 5 ký tự."); return; }
    if (message.trim().length < 10) { setSubmitError("Nội dung cần ít nhất 10 ký tự."); return; }
    if (context.customerMode === "GUEST" && (displayName.trim().length < 2 || !email.includes("@"))) { setSubmitError("Guest cần nhập họ tên và email hợp lệ."); return; }
    setSubmitting(true);
    const input = { subjectCode: subject, title: title.trim(), message: message.trim(), requestedPriority: priority, linkedOrderId: linkedOrderId || undefined, contact: context.customerMode === "GUEST" ? { displayName: displayName.trim(), email: email.trim(), phone: phone.trim() || undefined } : undefined, attachments };
    const fingerprint = JSON.stringify(input);
    if (pendingCreate.current?.fingerprint !== fingerprint) pendingCreate.current = { fingerprint, key: `support-ticket-${globalThis.crypto.randomUUID()}` };
    try {
      const uploadedAttachments = await uploadAttachmentFiles(
        attachments,
        attachmentFiles,
        (attachment) => attachment.mediaType === "application/pdf" ? "B2B_DOCUMENT" : "REFUND_EVIDENCE",
        (reference, ratio) => setUploadProgress((current) => ({ ...current, [reference]: ratio })),
      );
      const result = await supportService.create({ ...input, attachments: uploadedAttachments, idempotencyKey: pendingCreate.current.key }, scenario);
      pendingCreate.current = null;
      router.push(result.ticketPath);
    } catch (cause) {
      if (cause instanceof MediaUploadError) setSubmitError(`Không tải được tệp đính kèm: ${cause.message}`);
      else if (cause instanceof SupportApiError) { setSubmitError(cause.message); setExistingTicketId(cause.existingTicketId ?? ""); }
      else setSubmitError("Không thể gửi yêu cầu hỗ trợ lúc này.");
    } finally { setSubmitting(false); }
  }

  if (loading) return <main className="support-page"><div className="support-loading" aria-busy="true"><div /><div /></div></main>;
  if (!context) return <main className="support-page"><section className="return-state error" role="alert"><span>!</span><h1>{loadStatus === 401 ? "Đăng nhập để tiếp tục" : loadStatus === 403 ? "Bạn chưa có quyền mở trung tâm hỗ trợ" : "Chưa thể mở trung tâm hỗ trợ"}</h1><p>{loadStatus === 401 ? "Vui lòng đăng nhập để tiếp tục yêu cầu hỗ trợ." : loadError}</p><div>{loadStatus === 401 ? <Link className="primary-link" href="/login?returnUrl=%2Fsupport%2Frequest">Đăng nhập</Link> : null}<button className="secondary-button" onClick={() => void load()}>Thử lại</button><Link className="secondary-link" href="/">Về trang chủ</Link></div></section></main>;
  if (!context.subjects.length || !context.priorities.length) return <main className="support-page"><section className="return-state" role="status"><h1>Chưa có lựa chọn hỗ trợ</h1><p>Trung tâm hỗ trợ chưa có chủ đề hoặc mức độ ưu tiên để tiếp nhận yêu cầu. Vui lòng thử lại sau.</p><button className="secondary-button" onClick={() => void load()}>Thử lại</button><Link className="secondary-link" href="/">Về trang chủ</Link></section></main>;

  return <main className="support-page">
    <nav className="detail-breadcrumbs"><Link href="/">Trang chủ</Link><span>›</span><strong>Gửi yêu cầu hỗ trợ</strong></nav>
    <section className="support-hero"><span className="eyebrow">Trung tâm phục vụ Tri Kỷ &amp; thưởng trà Gói Huế</span><h1>Gửi Yêu Cầu Hỗ Trợ &amp; Trao Đổi Cùng Nghệ Nhân</h1><p>Mọi thắc mắc về nghệ thuật thưởng thức bánh mứt, phối ngự trà, tư vấn lễ vật biếu tặng hay tiến trình giao nhận, quý khách vui lòng gửi thông tin để Ban Chăm Sóc Tri Kỷ phản hồi chu toàn nhất.</p><div><b>Cam kết phản hồi trong vòng 2 giờ làm việc</b><span>● Nghệ nhân đang trực tiếp nhận</span></div></section>

    <div className="support-layout"><form className="support-form" onSubmit={submit}>
      <section className="support-card"><header><b>1</b><h2>Thông Tin Tri Kỷ Gửi Yêu Cầu</h2></header>{context.customerMode === "REGISTERED" && context.customer ? <div className="support-customer"><span>{context.customer.displayName.split(" ").slice(-2).map((part) => part[0]).join("")}</span><div><strong>{context.customer.displayName}</strong><small>{context.customer.phoneDisplay} · {context.customer.emailDisplay}</small></div>{context.customer.membershipLabel ? <em>{context.customer.membershipLabel}</em> : null}</div> : <div className="support-guest"><label><span>Họ và tên *</span><input value={displayName} onChange={(event) => setDisplayName(event.target.value)} autoComplete="name" /></label><label><span>Email *</span><input type="email" value={email} onChange={(event) => setEmail(event.target.value)} autoComplete="email" /></label><label><span>Điện thoại</span><input value={phone} onChange={(event) => setPhone(event.target.value)} autoComplete="tel" /></label></div>}</section>

      <section className="support-card"><header><b>2</b><h2>Chủ Đề Cần Trao Đổi Cùng Nghệ Nhân</h2></header><label className="support-field"><span>Chọn phạm vi chủ đề hỗ trợ *</span><select value={subject} onChange={(event) => setSubject(event.target.value as SupportSubjectCode)}>{context.subjects.map((item) => <option value={item.code} key={item.code}>{item.label}</option>)}</select><small>{context.subjects.find((item) => item.code === subject)?.description}</small></label></section>

      <section className="support-card"><header><b>3</b><h2>Liên Kết Đơn Hàng / Thức Quà Liên Quan</h2></header>{context.linkableOrders.length ? <><div className="support-order-toggle"><button className={!linkedOrderId ? "active" : ""} type="button" onClick={() => setLinkedOrderId("")}>Không liên kết</button>{context.linkableOrders.map((order) => <button className={linkedOrderId === order.orderId ? "active" : ""} type="button" onClick={() => setLinkedOrderId(order.orderId)} key={order.orderId}>#{order.orderNumber}</button>)}</div>{selectedOrder ? <div className="support-order"><span>▣</span><div><strong>Đơn hàng #{selectedOrder.orderNumber}</strong><small>{selectedOrder.summary}</small></div><em>{selectedOrder.statusLabel}</em></div> : <p className="support-hint">Ticket không liên kết vẫn được tiếp nhận. Chỉ chọn Order thực sự liên quan.</p>}</> : <p className="support-hint">Không có Order đã được xác minh để liên kết. Guest không được tự liên kết chỉ bằng mã dễ đoán.</p>}</section>

      <section className="support-card"><header><b>4</b><h2>Mức Độ Ưu Tiên Mong Muốn</h2></header><div className="support-priorities">{context.priorities.map((item) => <label className={priority === item.code ? "selected" : ""} key={item.code}><input type="radio" name="priority" checked={priority === item.code} onChange={() => setPriority(item.code)} /><span className="gh-emblem" aria-hidden="true" /><strong>{item.label}</strong><small>{item.description}</small><em>{item.responsePromiseLabel}</em></label>)}</div><p className="support-hint">Đây là mức độ khách đề nghị; hệ thống và CSKH xác định priority/SLA chính thức.</p></section>

      <section className="support-card"><header><b>5</b><h2>Nội Dung Yêu Cầu &amp; Trao Đổi Chi Tiết</h2></header><label className="support-field"><span>Tóm tắt tiêu đề yêu cầu *</span><input value={title} maxLength={160} onChange={(event) => setTitle(event.target.value)} placeholder="Ví dụ: Tư vấn cách bảo quản bánh và thưởng trà" /><small>{title.length}/160 ký tự</small></label><label className="support-field"><span>Chi tiết câu hỏi hoặc việc cần hỗ trợ *</span><textarea value={message} maxLength={3000} onChange={(event) => setMessage(event.target.value)} placeholder="Mô tả rõ bối cảnh và nội dung cần hỗ trợ…" /><small>{message.length}/3000 ký tự</small></label></section>

      <section className="support-card"><header><b>6</b><h2>Hình Ảnh &amp; Tài Liệu Minh Họa</h2></header><div className="support-upload"><span>⇧</span><strong>Nhấp để tải lên hoặc kéo thả hình ảnh, tài liệu</strong><small>JPEG, PNG, WebP, PDF · tối đa 5 tệp · 10 MiB/tệp</small><FilePicker multiple accept="image/jpeg,image/png,image/webp,application/pdf" ariaLabel="Hình ảnh và tài liệu minh họa" onChange={chooseFiles} /></div>{fileError ? <div className="status-notice error" role="alert">{fileError}</div> : null}<div className="support-files">{attachments.map((file) => <article key={file.clientReference}><span>{file.mediaType === "application/pdf" ? "PDF" : "Ảnh"}</span><div><strong>{file.fileName}</strong><small>{(file.sizeBytes / 1024 / 1024).toFixed(1)} MiB{submitting && uploadProgress[file.clientReference] !== undefined ? ` · đang tải ${Math.round(uploadProgress[file.clientReference] * 100)}%` : " · sẽ tải lên Media khi gửi"}</small></div><button type="button" onClick={() => removeAttachment(file.clientReference)}>×</button></article>)}</div></section>

      {submitError ? <div className="status-notice error" role="alert">{submitError}{existingTicketId ? <> <Link href={`/support/tickets/${encodeURIComponent(existingTicketId)}`}>Mở Ticket hiện có</Link></> : null}</div> : null}
      <div className="support-actions"><button className="primary-button" disabled={submitting}>{submitting ? <><span className="spinner" /> Đang gửi…</> : "Gửi Yêu Cầu Đến Ban Tri Kỷ"}</button><Link className="secondary-link" href="/">Hủy bỏ &amp; quay lại</Link></div>
    </form>

      <aside className="support-aside"><section className="support-hotline"><span className="eyebrow">Kênh trực tiếp khẩn cấp</span><h2>1900 68 Hue</h2><p>Dành cho việc tiệc gấp trong ngày. Hotline không thay thế Ticket và không tự thay đổi trạng thái nghiệp vụ.</p><a href="tel:190068483">Gọi ngay</a></section><section><span className="eyebrow">Cam kết phụng sự</span><h2>Tri Kỷ Cố Đô</h2><ul><li>Phản hồi theo service promise công khai.</li><li>Bảo mật nội dung và tệp theo quyền.</li><li>Mỗi Ticket có mã theo dõi duy nhất.</li></ul></section><section><span className="eyebrow">Hỏi nhanh đáp gọn</span><h2>Trước khi gửi</h2><details open><summary>Có cần liên kết Order?</summary><p>Không bắt buộc. Chỉ liên kết khi Order thực sự liên quan và thuộc quyền của bạn.</p></details><details><summary>Ảnh đã được tải lên thật chưa?</summary><p>Tệp đính kèm được tải lên Media Service trước khi gửi và gắn fileId vào ticket.</p></details></section></aside>
    </div>
  </main>;
}
