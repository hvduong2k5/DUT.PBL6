"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { optionsError, orderIdPattern, parseOptionsJson, parseReturnOptions, type ReturnOptions } from "./options-model";

class OptionsLookupError extends Error {}

export function ReturnOptionsSnapshot({ options }: { options: ReturnOptions }) {
  return <section className="support-card care-form" aria-label="Thông tin chuẩn bị trả hàng">
    <h2>Thông tin trả hàng</h2><Link href={`/orders/${encodeURIComponent(options.order_id)}`}>Xem đơn hàng</Link>
    <p>Dữ liệu lúc {new Date(options.captured_at).toLocaleString("vi-VN")}. Hạn theo Order: {new Date(options.eligibility_expires_at).toLocaleString("vi-VN")}.</p>
    <p className="care-hint">Số lượng dưới đây do Order báo tại thời điểm tra cứu, chưa trừ mọi yêu cầu đang xử lý. Đây không phải giữ chỗ, báo giá hoàn tiền hay xác nhận chấp thuận trả hàng.</p>
    {!options.lines.length ? <p>Order không báo sản phẩm còn số lượng có thể yêu cầu trả.</p> : <table className="care-table">
      <caption>Sản phẩm để tham khảo khi chuẩn bị yêu cầu</caption>
      <thead><tr><th scope="col">Sản phẩm</th><th scope="col">SKU</th><th scope="col">Đã mua</th><th scope="col">Order báo còn</th></tr></thead>
      <tbody>{options.lines.map(line => <tr key={line.order_line_id}><td>{line.product_name || "Sản phẩm"}</td><td>{line.sku || "—"}</td><td>{line.purchased_quantity}</td><td>{line.order_reported_available_quantity}</td></tr>)}</tbody>
    </table>}
    <p className="care-hint">Giới hạn khi tính năng tạo được mở: tối đa {options.max_requested_lines} dòng và {options.max_evidence_files} ảnh bằng chứng. Mọi điều kiện và số lượng phải được kiểm tra lại khi gửi yêu cầu.</p>
  </section>;
}

export function CustomerReturnOptions() {
  const [orderId, setOrderId] = useState("");
  const [options, setOptions] = useState<ReturnOptions | null>(null);
  const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    if (!options) return;
    const expires = Math.min(Date.parse(options.captured_at) + 180000, Date.parse(options.eligibility_expires_at));
    const timer = setTimeout(() => { setOptions(null); setError("Thông tin tham khảo đã cũ. Hãy tra cứu lại trước khi tiếp tục."); }, Math.max(0, expires - Date.now()));
    return () => clearTimeout(timer);
  }, [options]);

  async function lookup(event: React.FormEvent) {
    event.preventDefault(); if (busy) return;
    const id = orderId.trim(); setOptions(null); setError("");
    if (!orderIdPattern.test(id)) { setError("Nhập mã đơn UUID hợp lệ, dùng chữ thường."); return; }
    const controller = new AbortController(); pending.current?.abort(); pending.current = controller; setBusy(true);
    try {
      const response = await fetch(`/api/care-returns/returns/orders/${id}/intake-options`, {
        method: "GET", credentials: "include", cache: "no-store", redirect: "error",
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(15000)])
      });
      if (!response.ok) throw new OptionsLookupError(optionsError(response.status));
      const data = parseReturnOptions(parseOptionsJson(await response.text()), id);
      if (Math.min(Date.parse(data.captured_at) + 180000, Date.parse(data.eligibility_expires_at)) <= Date.now()) throw new OptionsLookupError("Thông tin tham khảo đã cũ. Hãy tra cứu lại.");
      if (pending.current === controller && !controller.signal.aborted) setOptions(data);
    } catch (cause) {
      if (pending.current === controller && !controller.signal.aborted) setError(cause instanceof OptionsLookupError ? cause.message : optionsError(503));
    } finally { if (pending.current === controller) { pending.current = null; setBusy(false); } }
  }
  return <main className="support-page">
    <h1>Chuẩn bị yêu cầu trả hàng</h1>
    <p>Chỉ tra cứu đơn hàng của bạn. Tạo hồ sơ mới chưa mở; không có thao tác giữ chỗ, gửi bằng chứng hay hoàn tiền trên màn hình này.</p>
    <nav><Link href="/care/returns">Hồ sơ của tôi</Link> · <Link href="/support/request">Liên hệ hỗ trợ</Link></nav>
    <form onSubmit={event => void lookup(event)}>
      <label htmlFor="return-order-id">Mã đơn hàng (UUID)</label>
      <input id="return-order-id" value={orderId} maxLength={36} autoComplete="off" spellCheck={false} onChange={event => {
        pending.current?.abort(); pending.current = null; setBusy(false); setOptions(null); setError(""); setOrderId(event.target.value);
      }} />
      <button type="submit" disabled={busy}>{busy ? "Đang tra cứu…" : "Tra cứu thông tin"}</button>
    </form>
    {busy && <p role="status">Đang lấy thông tin từ Order…</p>}
    {error && <p role="alert">{error}</p>}
    {options && <ReturnOptionsSnapshot options={options} />}
  </main>;
}
