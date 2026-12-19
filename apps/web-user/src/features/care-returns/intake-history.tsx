"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { orderIdPattern, parseOptionsJson } from "./options-model";
import { intakeHistoryError, parseCustomerIntakeHistory, type CustomerIntakeHistory } from "./intake-history-model";

class IntakeLookupError extends Error {}
const labels = { PENDING_LOCAL: "Cần kiểm tra: yêu cầu cục bộ chưa có hồ sơ", CASE_COMMITTED: "Đã tạo hồ sơ tại Care", CANCELLED_LOCAL: "Đã hủy cục bộ; chưa xác nhận trạng thái tại Order" };

export function CustomerIntakeHistorySnapshot({ history }: { history: CustomerIntakeHistory }) {
  return <section aria-label="Kết quả tra cứu intake cục bộ">
    <h2>Đơn hàng {history.order_id}</h2>
    <p>Quan sát cục bộ lúc {history.observed_at}. Trạng thái tiếp nhận tại Order: chưa tra cứu (NOT_QUERIED).</p>
    <p>Đây không phải xác nhận giải phóng giữ chỗ, đủ điều kiện trả hàng hay đã hoàn tiền. Không tự gửi lại bằng mã yêu cầu mới; liên hệ hỗ trợ nếu kết quả chưa rõ.</p>
    {!history.items.length ? <p>Không quan sát thấy intake đã lưu trên trang này. Kết quả trống không chứng minh Order chưa tiếp nhận yêu cầu. Hồ sơ cũ không có intake vẫn cần xem trong danh sách hồ sơ của tôi.</p> : <ul>{history.items.map(item => <li key={item.intake_id}>
      <p>Mã intake: {item.intake_id} · Ghi nhận lúc {item.created_at}</p>
      <p>{labels[item.local_state]}</p>
      {item.local_state === "CASE_COMMITTED" && <Link href={`/care/returns/${item.case_id}`}>Mở hồ sơ đã tạo</Link>}
    </li>)}</ul>}
    {history.has_more && <p>Còn dữ liệu ở trang sau. Các trang là những lần quan sát riêng, không phải toàn bộ lịch sử tại cùng một thời điểm.</p>}
  </section>;
}

export function CustomerIntakeHistoryWorkspace() {
  const [orderId, setOrderId] = useState("");
  const [history, setHistory] = useState<CustomerIntakeHistory | null>(null);
  const [lastQuery, setLastQuery] = useState<{ order: string; after: string } | null>(null);
  const [busy, setBusy] = useState(false); const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);
  useEffect(() => {
    if (!history) return;
    const timer = setTimeout(() => { setHistory(null); setError("Quan sát này đã cũ. Hãy tải lại thủ công; không suy luận trạng thái tại Order."); }, Math.max(0, Date.parse(history.observed_at) + 180000 - Date.now()));
    return () => clearTimeout(timer);
  }, [history]);

  async function lookup(order: string, after = "") {
    if (busy) return;
    setHistory(null); setError("");
    if (!orderIdPattern.test(order)) { setLastQuery(null); setError("Nhập mã đơn UUID hợp lệ, dùng chữ thường."); return; }
    setLastQuery({ order, after });
    const controller = new AbortController(); pending.current?.abort(); pending.current = controller; setBusy(true);
    try {
      const query = after ? `?after_intake_id=${after}` : "";
      const response = await fetch(`/api/care-returns/returns/orders/${order}/intakes${query}`, {
        method: "GET", credentials: "include", cache: "no-store", redirect: "error",
        signal: AbortSignal.any([controller.signal, AbortSignal.timeout(15000)])
      });
      if (!response.ok) throw new IntakeLookupError(intakeHistoryError(response.status));
      const data = parseCustomerIntakeHistory(parseOptionsJson(await response.text()), order, after);
      if (Date.parse(data.observed_at) + 180000 <= Date.now()) throw new IntakeLookupError("Quan sát này đã cũ. Hãy tải lại thủ công; không suy luận trạng thái tại Order.");
      if (pending.current === controller && !controller.signal.aborted) setHistory(data);
    } catch (cause) {
      if (pending.current === controller && !controller.signal.aborted) setError(cause instanceof IntakeLookupError ? cause.message : intakeHistoryError(503));
    } finally { if (pending.current === controller) { pending.current = null; setBusy(false); } }
  }
  return <main className="support-page">
    <h1>Tra cứu yêu cầu trả hàng cục bộ</h1>
    <p>Chỉ xem yêu cầu đã lưu của bạn. Màn hình này không tạo hồ sơ, retry, hủy yêu cầu, giải phóng giữ chỗ hay thực hiện hoàn tiền.</p>
    <nav><Link href="/care/returns">Hồ sơ của tôi</Link> · <Link href="/support/tickets">Liên hệ hỗ trợ</Link></nav>
    <form onSubmit={event => { event.preventDefault(); void lookup(orderId.trim()); }}>
      <label htmlFor="intake-order-id">Mã đơn hàng (UUID)</label>
      <input id="intake-order-id" value={orderId} maxLength={36} autoComplete="off" spellCheck={false} onChange={event => {
        pending.current?.abort(); pending.current = null; setBusy(false); setHistory(null); setLastQuery(null); setError(""); setOrderId(event.target.value);
      }} />
      <button type="submit" disabled={busy}>{busy ? "Đang tra cứu…" : "Tra cứu trang đầu"}</button>
    </form>
    {lastQuery && <button type="button" disabled={busy} onClick={() => void lookup(lastQuery.order, lastQuery.after)}>Tải lại trang</button>}
    {busy && <p role="status">Đang đọc dữ liệu cục bộ tại Care…</p>}
    {error && <p role="alert">{error}</p>}
    {history && <><CustomerIntakeHistorySnapshot history={history} />{history.has_more && <button type="button" disabled={busy} onClick={() => void lookup(history.order_id, history.next_after_intake_id)}>Xem trang sau</button>}</>}
  </main>;
}
