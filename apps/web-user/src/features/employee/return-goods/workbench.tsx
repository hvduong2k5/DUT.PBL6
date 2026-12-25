"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { browserGoodsGuard, GoodsSession, goodsGuardKey } from "./session";
import type { GoodsContext, GoodsReceipt } from "./model";
import styles from "../care-returns/workspace.module.css";

export function ReturnGoodsLink() {
  const { hasPermission } = useEmployeeSession();
  return hasPermission("RETURN_GOODS_VIEW") ? <Link className="warehouse-return-card" href="/admin/work/warehouse/returns"><span>Bước 1 · Hàng hoàn</span><strong>Nhận hàng hoàn — chờ kiểm nhận</strong><small>Xác nhận kiện hàng khách trả đã về kho theo đăng ký kiểm nhận.</small><b>Mở danh sách nhận hàng ›</b></Link> : null;
}

export function GoodsSnapshot({ context, receipt }: { context: GoodsContext; receipt?: GoodsReceipt }) {
  return <section aria-label="Đăng ký và biên nhận hàng hoàn"><p>Hồ sơ: {context.registration.case_id}</p>
    <p>Quyết định: {context.registration.decision_id} · phiên bản {context.registration.decision_version}</p><p>Chuyến hoàn: {context.registration.reverse_shipment_id}</p>
    <p>Đăng ký: {context.registration.request_id} · Kho nhận: {context.warehouse_id}</p>
    {receipt && <p>Biên nhận: {receipt.receipt_id} · {receipt.received_at} · RECEIVED_PENDING_INSPECTION</p>}
    <div className={styles.scroll}><table><caption>Số lượng bán lẻ — không phải đơn vị nguyên liệu/tồn kho</caption><thead><tr><th>SKU / dòng hồ sơ</th><th>Được duyệt</th><th>Thực nhận</th><th>Thiếu</th></tr></thead>
      <tbody>{context.approved_lines.map(l => { const q = receipt?.lines.find(r => r.case_line_id === l.case_line_id)?.received_quantity; return <tr key={l.case_line_id}><td>{l.sku}<br />{l.case_line_id}</td><td>{l.approved_quantity}</td><td>{q ?? "Chưa ghi nhận"}</td><td>{q === undefined ? "—" : l.approved_quantity - q}</td></tr>; })}</tbody></table></div>
    <p>Nhận hàng không phải kiểm nhận đạt, nhập tồn bán được hoặc hoàn tiền. Thiếu/thừa/hàng lạ cần đối soát riêng, không tự từ chối hoàn tiền.</p></section>;
}
export function ReturnGoodsWorkbench() {
  const { session, hasPermission } = useEmployeeSession();
  if (!hasPermission("RETURN_GOODS_VIEW")) return <p role="alert">Cần quyền RETURN_GOODS_VIEW đúng kho để xem hàng hoàn.</p>;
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
  return <main className={styles.workspace}><h1>Nhận hàng hoàn tại kho</h1><p>Chỉ nhận theo đăng ký kiểm nhận đã lưu; quyền kho được Identity và Inventory kiểm tra. Không thay đổi nghiệp vụ kho thông thường.</p>
    <label>Mã đăng ký kiểm nhận (request ID, không phải mã hồ sơ) <input value={input} disabled={busy || frozen} onChange={e => { session.conceal(); reset(); setInput(e.target.value); }} /></label>
    <button disabled={busy || wait > 0} onClick={() => { reset(); void session.lookup(input); }}>Tra cứu / đối soát{wait > 0 ? ` (${wait}s)` : ""}</button>
    {state.message && <p role={["blocked", "uncertain"].includes(state.phase) ? "alert" : "status"}>{state.message}</p>}
    {state.context && <GoodsSnapshot context={state.context} receipt={state.receipt} />}
    {receive && state.phase === "ready" && state.context && <fieldset><legend>Kiểm đếm thực nhận</legend>
      {state.context.approved_lines.map(l => <label key={l.case_line_id}>{l.sku} · {l.case_line_id} (tối đa {l.approved_quantity}) <input inputMode="numeric" value={counts[l.case_line_id] ?? ""} onChange={e => { setCounts({ ...counts, [l.case_line_id]: e.target.value }); setConfirmed(false); }} /></label>)}
      <label>Lý do nhận hàng (riêng tư, tối đa 1000 byte UTF-8) <textarea value={reason} onChange={e => { setReason(e.target.value); setConfirmed(false); }} /></label>
      <label><input type="checkbox" checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />Tôi đã kiểm đếm đúng đăng ký/kho và mọi dòng hàng, chưa gửi hoặc mất lệnh gốc; đây là một lần ghi nhận cuối cùng, không nhận cộng dồn.</label>
      <button disabled={!confirmed || wait > 0 || input.trim() !== state.context.registration.request_id} onClick={() => void session.submit(counts, reason, confirmed)}>Xác nhận nhận hàng — chờ kiểm nhận</button></fieldset>}
    {frozen && <button disabled={busy || wait > 0 || state.retryAllowed === false || !receive} onClick={() => void session.submit()}>Gửi lại đúng lệnh nhận gốc</button>}
    {!receive && <p>Chỉ xem; cần RETURN_GOODS_RECEIVE cùng phạm vi kho để nhận hàng.</p>}
    <p>Không tự gửi lại. Lệnh gốc chỉ giữ trong bộ nhớ; trình duyệt chỉ lưu dấu chặn ngẫu nhiên. Mất trang/bản gốc phải đối soát, không xóa dấu để tạo khóa mới.</p></main>;
}
