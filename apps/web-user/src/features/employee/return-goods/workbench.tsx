"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { browserGoodsGuard, GoodsSession, goodsGuardKey } from "./session";
import type { GoodsContext, GoodsReceipt } from "./model";

export function ReturnGoodsLink() {
  const { hasPermission } = useEmployeeSession();
  return hasPermission("RETURN_GOODS_VIEW") ? <Link className="warehouse-return-card" href="/admin/work/warehouse/returns"><span>Bước 1 · Hàng hoàn</span><strong>Nhận hàng hoàn — chờ kiểm nhận</strong><small>Xác nhận kiện hàng khách trả đã về kho theo đăng ký kiểm nhận.</small><b>Mở trang nhận hàng ›</b></Link> : null;
}

const formatTime = (value: string) => {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString("vi-VN");
};

export function GoodsSnapshot({ context, receipt }: { context: GoodsContext; receipt?: GoodsReceipt }) {
  return <section className="wr-snapshot" aria-label="Đăng ký và biên nhận hàng hoàn">
    <h3>Thông tin đăng ký kiểm nhận</h3>
    <dl className="wr-meta">
      <div><dt>Mã hồ sơ đổi trả</dt><dd>{context.registration.case_id}</dd></div>
      <div><dt>Mã đăng ký kiểm nhận</dt><dd>{context.registration.request_id}</dd></div>
      <div><dt>Mã chuyến hàng hoàn</dt><dd>{context.registration.reverse_shipment_id}</dd></div>
      <div><dt>Quyết định duyệt</dt><dd>{context.registration.decision_id} · phiên bản {context.registration.decision_version}</dd></div>
      <div><dt>Kho nhận</dt><dd>{context.warehouse_id}</dd></div>
      {receipt && <div><dt>Biên nhận nhận hàng</dt><dd>{receipt.receipt_id}<span className="wr-code">Nhận lúc {formatTime(receipt.received_at)}</span></dd></div>}
      {receipt && <div><dt>Trạng thái</dt><dd><span className="wr-status">Đã nhận — chờ kiểm nhận</span></dd></div>}
    </dl>
    <div className="wr-table-wrap"><table className="admin-table"><caption>Số lượng hàng hoàn theo đăng ký (đơn vị bán lẻ)</caption>
      <thead><tr><th>Mã hàng (SKU)</th><th>Số lượng được duyệt</th><th>Số lượng thực nhận</th><th>Còn thiếu</th></tr></thead>
      <tbody>{context.approved_lines.map(l => { const q = receipt?.lines.find(r => r.case_line_id === l.case_line_id)?.received_quantity; return <tr key={l.case_line_id}><td><strong>{l.sku}</strong><span className="wr-code">Dòng hồ sơ: {l.case_line_id}</span></td><td>{l.approved_quantity}</td><td>{q ?? "Chưa ghi nhận"}</td><td>{q === undefined ? "—" : l.approved_quantity - q}</td></tr>; })}</tbody></table></div>
    <p className="wr-note">Nhận hàng chỉ xác nhận kiện hàng đã về kho — không phải kiểm nhận đạt, chưa nhập lại tồn bán được và chưa hoàn tiền. Hàng thiếu, thừa hoặc không đúng đăng ký cần đối soát riêng, không tự từ chối hoàn tiền.</p>
  </section>;
}
export function ReturnGoodsWorkbench() {
  const { session, hasPermission } = useEmployeeSession();
  if (!hasPermission("RETURN_GOODS_VIEW")) return <section className="wr-panel" id="receiving"><p className="wr-message" role="alert">Bạn chưa có quyền xem hàng hoàn tại kho này. Vui lòng liên hệ quản trị viên để được cấp quyền.</p></section>;
  return <Receiving key={session.employee.employeeId} owner={session.employee.employeeId} receive={hasPermission("RETURN_GOODS_RECEIVE")} />;
}
function Receiving({ owner, receive }: { owner: string; receive: boolean }) {
  const [session] = useState(() => new GoodsSession({ fetch: (...args) => fetch(...args), guard: browserGoodsGuard(), uuid: () => crypto.randomUUID(), now: () => Date.now() }, owner));
  const state = useSyncExternalStore(session.subscribe, session.getSnapshot, session.getServerSnapshot);
  const [input, setInput] = useState(""); const [counts, setCounts] = useState<Record<string, string>>({}); const [reason, setReason] = useState(""); const [confirmed, setConfirmed] = useState(false); const [now, setNow] = useState(() => Date.now());
  const reset = () => { setCounts({}); setReason(""); setConfirmed(false); };
  useEffect(() => {
    session.mount();
    const hide = () => { if (document.visibilityState === "hidden") { session.conceal(); setCounts({}); setReason(""); setConfirmed(false); setInput(""); } };
    const leave = (e: BeforeUnloadEvent) => { if (session.hasOriginal()) { e.preventDefault(); e.returnValue = ""; } };
    const pagehide = () => { session.dispose(); setCounts({}); setReason(""); setConfirmed(false); setInput(""); };
    const pageshow = (e: PageTransitionEvent) => { if (e.persisted) session.mount(); };
    const storage = (e: StorageEvent) => { if (e.key === goodsGuardKey || e.key === null) { session.observeGuard(); setCounts({}); setReason(""); setConfirmed(false); setInput(""); } };
    document.addEventListener("visibilitychange", hide); window.addEventListener("beforeunload", leave); window.addEventListener("pagehide", pagehide); window.addEventListener("pageshow", pageshow); window.addEventListener("storage", storage);
    return () => { session.dispose(); document.removeEventListener("visibilitychange", hide); window.removeEventListener("beforeunload", leave); window.removeEventListener("pagehide", pagehide); window.removeEventListener("pageshow", pageshow); window.removeEventListener("storage", storage); };
  }, [session]);
  useEffect(() => { if (!state.retryAt) return; const timer = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(timer); }, [state.retryAt]);
  const busy = state.phase === "loading" || state.phase === "sending", frozen = session.hasOriginal();
  const wait = Math.max(0, Math.ceil(((state.retryAt ?? 0) - now) / 1000));
  return <section className="wr-panel" id="receiving" aria-label="Nhận hàng hoàn tại kho">
    <header className="wr-panel-head">
      <span className="wr-eyebrow">Bước 1 · Hàng hoàn</span>
      <h2>Nhận hàng hoàn tại kho</h2>
      <p>Tra cứu đăng ký kiểm nhận, kiểm đếm số lượng thực tế trong kiện hàng rồi xác nhận đã nhận. Hàng sau đó chờ kiểm nhận ở Bước 2.</p>
    </header>
    <div className="wr-lookup">
      <label className="wr-field">Mã đăng ký kiểm nhận
        <input value={input} disabled={busy || frozen} placeholder="Dán mã đăng ký kiểm nhận vào đây" onChange={e => { session.conceal(); reset(); setInput(e.target.value); }} />
        <small>Mã này nằm trên đăng ký kiểm nhận của hồ sơ đổi trả, không phải mã hồ sơ.</small>
      </label>
      <button type="button" className="admin-primary-button" disabled={busy || wait > 0} onClick={() => { reset(); void session.lookup(input); }}>{busy ? "Đang tra cứu…" : wait > 0 ? `Thử lại sau ${wait} giây` : "Tra cứu đăng ký"}</button>
    </div>
    {state.message && <p className="wr-message" role={["blocked", "uncertain"].includes(state.phase) ? "alert" : "status"}>{state.message}</p>}
    {state.context && <GoodsSnapshot context={state.context} receipt={state.receipt} />}
    {receive && state.phase === "ready" && state.context && <fieldset className="wr-form"><legend>Kiểm đếm số lượng thực nhận</legend>
      <div className="wr-count-grid">
        {state.context.approved_lines.map(l => <label className="wr-field" key={l.case_line_id}>Số lượng thực nhận — {l.sku}
          <input inputMode="numeric" placeholder="0" value={counts[l.case_line_id] ?? ""} onChange={e => { setCounts({ ...counts, [l.case_line_id]: e.target.value }); setConfirmed(false); }} />
          <small>Được duyệt tối đa {l.approved_quantity}. Nhập 0 nếu dòng này không có trong kiện hàng.</small>
        </label>)}
      </div>
      <label className="wr-field">Ghi chú khi nhận hàng
        <textarea value={reason} placeholder="Ví dụ: kiện hàng nguyên vẹn, đủ số lượng theo đăng ký" onChange={e => { setReason(e.target.value); setConfirmed(false); }} />
        <small>Ghi chú nội bộ, tối đa khoảng 1.000 ký tự.</small>
      </label>
      <label className="wr-check"><input type="checkbox" checked={confirmed} onChange={e => setConfirmed(e.target.checked)} /><span>Tôi đã kiểm đếm đúng đăng ký, đúng kho và mọi dòng hàng. Đây là lần ghi nhận cuối cùng, không nhận cộng dồn thêm sau này.</span></label>
      <div className="wr-actions">
        <button type="button" className="admin-primary-button" disabled={!confirmed || wait > 0 || input.trim() !== state.context.registration.request_id} onClick={() => void session.submit(counts, reason, confirmed)}>Xác nhận đã nhận hàng</button>
        {!confirmed && <small>Đánh dấu ô xác nhận ở trên để bật nút này.</small>}
      </div>
    </fieldset>}
    {frozen && <div className="wr-actions"><button type="button" className="admin-secondary-button" disabled={busy || wait > 0 || state.retryAllowed === false || !receive} onClick={() => void session.submit()}>Gửi lại đúng lệnh nhận hàng trước đó</button></div>}
    {!receive && <p className="wr-viewonly">Bạn đang ở chế độ <strong>Chỉ xem</strong>. Cần quyền nhận hàng hoàn tại kho này mới xác nhận nhận hàng được — liên hệ quản trị viên nếu cần cấp quyền.</p>}
    <p className="wr-note">Lưu ý: hệ thống không tự gửi lại lệnh nhận hàng. Nếu trang bị đóng hoặc mất kết nối giữa chừng, hãy tra cứu lại mã đăng ký để đối soát trước khi thao tác tiếp.</p>
  </section>;
}
