"use client";

import { FilePicker } from "@/components/file-picker";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { ReturnCreateSession, browserIntakeGuard, intakeGuardKey } from "./create-session";
import { ReturnEvidenceJob, validateEvidenceFile } from "./create-evidence";
import { ReturnOptionsSnapshot } from "./options";

interface EvidenceRow { job: ReturnEvidenceJob; name: string; id?: string; error?: string }
const bytes = (value: string) => new TextEncoder().encode(value).length;

export function CustomerReturnCreate({ initialOrderId = "", allowExchange = false }: { initialOrderId?: string; allowExchange?: boolean } = {}) {
  const [session] = useState(() => new ReturnCreateSession({ fetch: (...args) => fetch(...args), guard: browserIntakeGuard(), uuid: () => crypto.randomUUID(), now: () => Date.now() }));
  const state = useSyncExternalStore(session.subscribe, session.getSnapshot, session.getServerSnapshot);
  const [exchange, setExchange] = useState(false);
  const [order, setOrder] = useState(initialOrderId); const [reason, setReason] = useState(""); const [note, setNote] = useState("");
  const [quantities, setQuantities] = useState<Record<string, string>>({}); const [fresh, setFresh] = useState(false);
  const [files, setFiles] = useState<EvidenceRow[]>([]); const [uploading, setUploading] = useState(false); const [error, setError] = useState("");
  const [now, setNow] = useState(0); const upload = useRef<AbortController | null>(null); const uploadEpoch = useRef(0);
  const abortUpload = useCallback(() => { uploadEpoch.current++; upload.current?.abort(); upload.current = null; }, []);
  const clear = useCallback(() => { abortUpload(); setExchange(false); setUploading(false); setFiles([]); setQuantities({}); setReason(""); setNote(""); setFresh(false); setError(""); setOrder(""); }, [abortUpload]);
  useEffect(() => {
    session.mount();
    const hide = () => { if (document.visibilityState === "hidden") { session.conceal(); clear(); } };
    const leave = (event: BeforeUnloadEvent) => { if (session.hasFrozen()) { event.preventDefault(); event.returnValue = ""; } };
    const pagehide = () => { session.dispose(); clear(); };
    const pageshow = (event: PageTransitionEvent) => { if (event.persisted) { clear(); session.mount(); } };
    const storage = (event: StorageEvent) => { if (event.key === intakeGuardKey || event.key === null) { session.observeGuard(); if (session.getSnapshot().phase === "blocked") clear(); } };
    window.addEventListener("beforeunload", leave); window.addEventListener("pagehide", pagehide); window.addEventListener("pageshow", pageshow); window.addEventListener("storage", storage); document.addEventListener("visibilitychange", hide);
    return () => { abortUpload(); session.dispose(); window.removeEventListener("beforeunload", leave); window.removeEventListener("pagehide", pagehide); window.removeEventListener("pageshow", pageshow); window.removeEventListener("storage", storage); document.removeEventListener("visibilitychange", hide); };
  }, [session, clear, abortUpload]);
  useEffect(() => { if (!state.retryAt) return; const timer = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(timer); }, [state.retryAt]);
  useEffect(() => {
    if (!state.options) return;
    const expires = Math.min(Date.parse(state.options.captured_at) + 180000, Date.parse(state.options.eligibility_expires_at));
    const timer = setTimeout(() => { session.cancelPreparation(); clear(); setError("Thông tin Order đã cũ. Tra cứu lại trước khi tạo yêu cầu mới."); }, Math.max(0, expires - Date.now()));
    return () => clearTimeout(timer);
  }, [state.options, session, clear]);

  async function processRows(rows: EvidenceRow[], incoming: File[] = []) {
    if (upload.current || state.phase !== "ready") return;
    const epoch = ++uploadEpoch.current; const controller = new AbortController(); upload.current = controller; setUploading(true); setError("");
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(90000)]);
    const next = [...rows];
    try {
      const owner = await session.evidenceOwner(signal);
      for (const file of incoming) { validateEvidenceFile(file); next.push({ job: new ReturnEvidenceJob(file, owner, (...args) => fetch(...args), () => crypto.randomUUID(), window.location.origin), name: file.name }); }
      if (next.length > 6) throw new Error("Mỗi yêu cầu có tối đa 6 ảnh. Bỏ ảnh trước khi chọn thêm.");
      if (epoch !== uploadEpoch.current || controller.signal.aborted) return;
      setFiles([...next]);
      for (let index = 0; index < next.length; index++) {
        if (next[index].id) continue;
        try { const id = await next[index].job.run(signal); next[index] = { ...next[index], id, error: undefined }; }
        catch { next[index] = { ...next[index], error: "Chưa xác minh được ảnh; thử lại đúng tác vụ ảnh hoặc bỏ ảnh." }; }
        if (epoch !== uploadEpoch.current || controller.signal.aborted) return;
        await session.evidenceOwner(signal);
        setFiles([...next]);
      }
    } catch { if (epoch === uploadEpoch.current && !controller.signal.aborted) { if (session.getSnapshot().phase !== "ready") clear(); else setError("Không tải được ảnh. Kiểm tra phiên, giới hạn 6 ảnh JPEG/PNG/WebP ≤10 MiB và thử lại."); } }
    finally { if (epoch === uploadEpoch.current) { upload.current = null; setUploading(false); } }
  }
  const selected = state.options?.lines.filter(line => Number(quantities[line.order_line_id] ?? "0") > 0) ?? [];
  const invalidQuantity = state.options?.lines.some(line => { const value = quantities[line.order_line_id] ?? "0"; return !/^(?:0|[1-9][0-9]*)$/u.test(value) || !Number.isSafeInteger(Number(value)) || Number(value) > Math.min(line.order_reported_available_quantity, 2147483647); });
  const canSubmit = fresh && !!reason.trim() && bytes(reason.trim()) <= 50 && bytes(note.trim()) <= 2000 && selected.length > 0 && selected.length <= 50 && !invalidQuantity && !uploading && files.every(file => !!file.id);
  return <main className="support-page care-page">
    <nav className="detail-breadcrumbs"><Link href="/">Trang chủ</Link><span>›</span><strong>Yêu cầu trả hàng</strong></nav>
    <header className="support-hero">
      <span className="eyebrow">Chăm sóc khách hàng</span>
      <h1>Tạo yêu cầu trả hàng mới</h1>
      <p>Chỉ dành cho yêu cầu mới đầu tiên của đơn. Đã từng gửi, mất khóa hoặc không rõ kết quả? Hãy tra cứu/hỗ trợ thay vì tạo yêu cầu thay thế.</p>
      <p>Bản gốc chỉ giữ trong bộ nhớ trang. Trình duyệt chỉ lưu dấu chặn ngẫu nhiên, không lưu ghi chú, ảnh, mã đơn, khóa retry hay token. Dấu chặn không chứng minh trạng thái Order và không tự hết hạn.</p>
      <nav className="care-links"><Link href="/care/returns">Hồ sơ của tôi</Link><Link href="/care/returns/intakes">Tra cứu intake cục bộ</Link><Link href="/support/tickets">Liên hệ hỗ trợ</Link></nav>
    </header>
    {state.message && <p className="status-notice info" role={state.phase === "sending" || state.phase === "preparing" ? "status" : "alert"}>{state.message}</p>}
    {error && <p className="status-notice error" role="alert">{error}</p>}
    {["idle", "preparing", "ready"].includes(state.phase) && <form className="support-card care-lookup" onSubmit={event => { event.preventDefault(); if (!uploading) { clear(); setOrder(order.trim()); void session.prepare(order.trim()); } }}>
      <label className="support-field">Mã đơn hàng (UUID)<input value={order} maxLength={36} autoComplete="off" spellCheck={false} disabled={uploading} onChange={event => { session.cancelPreparation(); clear(); setOrder(event.target.value); }} /></label>
      <button className="secondary-button" disabled={state.phase === "preparing" || uploading}>Tra cứu trước khi tạo</button>
    </form>}
    {state.phase === "ready" && state.options && <>
      <ReturnOptionsSnapshot options={state.options} />
      <form className="support-card care-form" onSubmit={event => { event.preventDefault(); if (!canSubmit || upload.current) return; setError(""); void session.submit({ resolution: allowExchange && exchange ? "EXCHANGE_SAME_SKU" : "RETURN_AND_REFUND", reason, note, fresh, lines: selected.map(line => ({ order_line_id: line.order_line_id, quantity: Number(quantities[line.order_line_id]) })), evidence: files.map(file => file.id!) }); }}>
        {allowExchange && <fieldset className="care-choices" disabled={uploading}>
          <legend>Bạn muốn xử lý thế nào?</legend>
          <label><input type="radio" name="resolution" checked={!exchange} onChange={() => { setExchange(false); setFresh(false); }} />Trả hàng và hoàn tiền</label>
          <label><input type="radio" name="resolution" checked={exchange} onChange={() => { setExchange(true); setFresh(false); }} />Đổi đúng sản phẩm và quy cách đã mua</label>
          {exchange && <p>Kho cần nhận và kiểm tra hàng cũ trước khi chuẩn bị hàng thay thế. Yêu cầu đổi không kèm hoàn tiền.</p>}
        </fieldset>}
        <h2>Chọn sản phẩm và số lượng</h2>
        {state.options.lines.map(line => <label className="care-quantity" key={line.order_line_id}><span>{line.product_name || line.sku || "Sản phẩm"} — số lượng muốn trả</span><input type="number" min={0} max={Math.min(line.order_reported_available_quantity, 2147483647)} step={1} disabled={uploading} value={quantities[line.order_line_id] ?? "0"} onChange={event => setQuantities(current => ({ ...current, [line.order_line_id]: event.target.value }))} /></label>)}
        <p className="care-hint">Chọn 1–50 dòng. Số lượng chỉ là tham khảo, Order sẽ kiểm tra lại khi gửi.</p>
        <label className="support-field">Lý do trả hàng<input value={reason} maxLength={50} disabled={uploading} onChange={event => setReason(event.target.value)} /></label><p className="care-count">{bytes(reason.trim())}/50 byte</p>
        <label className="support-field">Ghi chú<textarea value={note} maxLength={2000} disabled={uploading} onChange={event => setNote(event.target.value)} /></label><p className="care-count">{bytes(note.trim())}/2000 byte</p>
        <label className="support-field">Ảnh bằng chứng (không bắt buộc)<FilePicker multiple accept="image/jpeg,image/png,image/webp" disabled={uploading || files.length >= 6} ariaLabel="Ảnh bằng chứng" onChange={event => { const incoming = Array.from(event.target.files ?? []); event.target.value = ""; if (incoming.length) void processRows(files, incoming); }} /></label>
        <p className="care-hint">Chỉ ảnh đã xác minh READY/CLEAN mới được gắn vào yêu cầu; tối đa 6 ảnh, 10 MiB/ảnh. Không nhập URL hoặc mã tệp thủ công.</p>
        {uploading && <p role="status">Đang tải và xác minh ảnh…</p>}
        <ul className="care-files">{files.map((file, index) => <li key={index}>{file.name} — {file.id ? "Đã xác minh" : file.error ?? "Đang xử lý"} <button className="secondary-button" type="button" disabled={uploading} onClick={() => setFiles(current => current.filter((_, position) => position !== index))}>Bỏ ảnh {index + 1}</button></li>)}</ul>
        {files.some(file => !file.id) && <button className="secondary-button" type="button" disabled={uploading} onClick={() => void processRows(files)}>Thử lại tác vụ ảnh chưa xác minh</button>}
        <label className="care-check"><input type="checkbox" checked={fresh} disabled={uploading} onChange={event => setFresh(event.target.checked)} />Đây là yêu cầu mới đầu tiên, không phải gửi lại một lần đã gửi hoặc đã mất bản gốc. Tôi hiểu đóng/đổi trang có thể mất bản gốc và cần hỗ trợ đối soát.</label>
        <button className="primary-button" disabled={!canSubmit}>Khóa bản gốc và gửi yêu cầu mới</button>
      </form>
    </>}
    {state.phase === "uncertain" && <section className="support-card care-form">
      <p>Không sửa nội dung, không tạo khóa khác, không xóa dấu chặn để gửi mới. Mọi lỗi có thể xuất hiện sau khi hồ sơ đã được lưu.</p>
      {state.retryAt && state.retryAt > now && <p>Chờ tối thiểu đến {new Date(state.retryAt).toISOString()}; hệ thống không tự retry.</p>}
      {state.retryAllowed !== false ? <button className="primary-button" type="button" disabled={!!state.retryAt && state.retryAt > now} onClick={() => void session.submit()}>Thử lại đúng bản gốc</button> : <p>Phản hồi yêu cầu xem xét thủ công; hãy liên hệ hỗ trợ, không tự sửa yêu cầu đã khóa.</p>}
    </section>}
    {state.phase === "committed" && state.receipt && <section className="support-card care-form" aria-label="Biên nhận yêu cầu trả hàng"><h2>Đã tạo hồ sơ trả hàng</h2><dl><dt>Thời điểm gửi</dt><dd>{new Date(state.receipt.created_at).toLocaleString("vi-VN")}</dd></dl><Link className="primary-link" href={`/care/returns/${state.receipt.case_id}`}>Xem hồ sơ vừa tạo</Link></section>}
  </main>;
}
