"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { ReplacementDesk } from "./replacements";
import Link from "next/link";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { ReturnGoodsWorkbench, GoodsSnapshot } from "../return-goods/workbench";
import { browserExaminationGuard, ExaminationSession, examinationGuardKey } from "./session";
import type { Examination, ExaminationContext, ExaminationCounts } from "./model";

export function ReturnExaminationLink() {
  const { hasPermission } = useEmployeeSession();
  return hasPermission("RETURN_GOODS_INSPECTION_VIEW") ? <Link className="warehouse-return-card" href="/admin/work/warehouse/returns#examination"><span>Bước 2 · Hàng hoàn</span><strong>Kiểm nhận hàng hoàn — chờ xử lý</strong><small>Kiểm tra tình trạng hàng đã nhận để nhập lại kho, cách ly hoặc hủy.</small><b>Mở trang kiểm nhận ›</b></Link> : null;
}
export function ReturnWarehouseReturns({ receiving, examinations, replacements }: { receiving: boolean; examinations: boolean; replacements?: boolean }) {
  const { hasPermission } = useEmployeeSession();
  const receive = receiving && hasPermission("RETURN_GOODS_VIEW"), inspect = examinations && hasPermission("RETURN_GOODS_INSPECTION_VIEW");
  const issue = replacements && hasPermission("RETURN_REPLACEMENT_ISSUE");
  if (!receive && !inspect && !issue) return <div className="admin-page warehouse-returns-page"><p className="wr-message" role="alert">Bạn chưa có quyền nhận hàng hoàn hoặc kiểm nhận tại kho này. Vui lòng liên hệ quản trị viên để được cấp quyền.</p>
    <div className="wr-actions"><Link className="admin-secondary-button" href="/admin/work/warehouse">← Trở lại Nhập kho</Link></div></div>;
  return <div className="admin-page warehouse-returns-page">
    <header className="admin-page-header">
      <div>
        <nav>Admin <span>›</span> Công việc của tôi <span>›</span> Kho <span>›</span> Hàng hoàn</nav>
        <h1>Hàng hoàn tại kho</h1>
        <p>Xử lý hàng khách trả về theo hai bước: nhận kiện hàng vào kho, sau đó kiểm nhận tình trạng từng món trước khi quyết định nhập lại kho, cách ly hoặc hủy.</p>
      </div>
      <div className="admin-page-actions"><Link className="admin-secondary-button" href="/admin/work/warehouse">← Trở lại Nhập kho</Link></div>
    </header>
    {(receive || inspect) && <div className="warehouse-return-actions">
      {receive && <a className="warehouse-return-card" href="#receiving"><span>Bước 1 · Hàng hoàn</span><strong>Nhận hàng hoàn — chờ kiểm nhận</strong><small>Xác nhận kiện hàng khách trả đã về kho theo đăng ký kiểm nhận.</small><b>Đến Bước 1 ›</b></a>}
      {inspect && <a className="warehouse-return-card" href="#examination"><span>Bước 2 · Hàng hoàn</span><strong>Kiểm nhận hàng hoàn — chờ xử lý</strong><small>Kiểm tra tình trạng hàng đã nhận để nhập lại kho, cách ly hoặc hủy.</small><b>Đến Bước 2 ›</b></a>}
    </div>}
    {issue && <ReplacementDesk />}
    {receive && <ReturnGoodsWorkbench />}
    {inspect && <ReturnExaminationWorkbench />}
  </div>;
}
export function ExaminationSnapshot({ context, examination }: { context: ExaminationContext; examination?: Examination }) {
  const skuOf = (id: string) => context.approved_lines.find(a => a.case_line_id === id)?.sku;
  return <div className="wr-snapshot">
    <GoodsSnapshot context={{ ...context, contract_version: "inventory-return-goods-context.v1", receipt: context.goods_receipt }} receipt={context.goods_receipt} />
    {examination && <section className="wr-snapshot" aria-label="Kết quả kiểm nhận hàng hoàn">
      <h3>Kết quả kiểm nhận đã ghi nhận</h3>
      <dl className="wr-meta">
        <div><dt>Mã phiếu kiểm nhận</dt><dd>{examination.inspection_id}</dd></div>
        <div><dt>Thời gian ghi nhận</dt><dd>{new Date(examination.recorded_at).toLocaleString("vi-VN")}</dd></div>
        <div><dt>Trạng thái</dt><dd><span className="wr-status">Đã kiểm nhận — hàng đang cách ly, chờ quyết định xử lý</span></dd></div>
      </dl>
      <div className="wr-table-wrap"><table className="admin-table"><caption>Tình trạng hàng ghi nhận khi kiểm nhận</caption>
        <thead><tr><th>Mã hàng (SKU)</th><th>Nguyên vẹn</th><th>Hư hỏng</th><th>Chưa xác định</th></tr></thead>
        <tbody>{examination.lines.map(l => <tr key={l.case_line_id}><td><strong>{skuOf(l.case_line_id) ?? "—"}</strong><span className="wr-code">Dòng hồ sơ: {l.case_line_id}</span></td><td>{l.intact_quantity}</td><td>{l.damaged_quantity}</td><td>{l.undetermined_quantity}</td></tr>)}</tbody></table></div>
    </section>}
    <p className="wr-note">“Nguyên vẹn” chỉ là quan sát bên ngoài khi kiểm nhận — không xác nhận an toàn thực phẩm, chưa nhập lại tồn bán được và chưa quyết định hoàn tiền. Biên nhận nhận hàng ở Bước 1 không sửa được tại đây.</p>
  </div>;
}
export function ReturnExaminationWorkbench() {
  const { session, hasPermission } = useEmployeeSession();
  if (!hasPermission("RETURN_GOODS_INSPECTION_VIEW")) return <section className="wr-panel" id="examination"><p className="wr-message" role="alert">Bạn chưa có quyền xem kiểm nhận hàng hoàn tại kho này. Vui lòng liên hệ quản trị viên để được cấp quyền.</p></section>;
  return <Examining key={session.employee.employeeId} owner={session.employee.employeeId} inspect={hasPermission("RETURN_GOODS_INSPECT")} />;
}
function Examining({ owner, inspect }: { owner: string; inspect: boolean }) {
  const [session] = useState(() => new ExaminationSession({ fetch: (...args) => fetch(...args), guard: browserExaminationGuard(), uuid: () => crypto.randomUUID(), now: () => Date.now() }, owner));
  const state = useSyncExternalStore(session.subscribe, session.getSnapshot, session.getServerSnapshot);
  const [input, setInput] = useState(""); const [counts, setCounts] = useState<ExaminationCounts>({}); const [reason, setReason] = useState(""); const [confirmed, setConfirmed] = useState(false); const [now, setNow] = useState(() => Date.now());
  const reset = () => { setCounts({}); setReason(""); setConfirmed(false); };
  useEffect(() => {
    session.mount();
    const clear = () => { setCounts({}); setReason(""); setConfirmed(false); setInput(""); };
    const hide = () => { if (document.visibilityState === "hidden") { session.conceal(); clear(); } };
    const leave = (e: BeforeUnloadEvent) => { if (session.hasOriginal()) { e.preventDefault(); e.returnValue = ""; } };
    const pagehide = () => { session.dispose(); clear(); };
    const pageshow = (e: PageTransitionEvent) => { if (e.persisted) session.mount(); };
    const storage = (e: StorageEvent) => { if (e.key === examinationGuardKey || e.key === null) { session.observeGuard(); clear(); } };
    document.addEventListener("visibilitychange", hide); window.addEventListener("beforeunload", leave); window.addEventListener("pagehide", pagehide); window.addEventListener("pageshow", pageshow); window.addEventListener("storage", storage);
    return () => { session.dispose(); document.removeEventListener("visibilitychange", hide); window.removeEventListener("beforeunload", leave); window.removeEventListener("pagehide", pagehide); window.removeEventListener("pageshow", pageshow); window.removeEventListener("storage", storage); };
  }, [session]);
  useEffect(() => { if (!state.retryAt) return; const timer = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(timer); }, [state.retryAt]);
  const busy = state.phase === "loading" || state.phase === "sending", frozen = session.hasOriginal();
  const wait = Math.max(0, Math.ceil(((state.retryAt ?? 0) - now) / 1000));
  const update = (id: string, field: "intact" | "damaged" | "undetermined", value: string) => { setCounts(c => ({ ...c, [id]: { ...(c[id] ?? { intact: "", damaged: "", undetermined: "" }), [field]: value } })); setConfirmed(false); };
  return <section className="wr-panel" id="examination" aria-label="Kiểm nhận hàng hoàn tại kho">
    <header className="wr-panel-head">
      <span className="wr-eyebrow">Bước 2 · Hàng hoàn</span>
      <h2>Kiểm nhận hàng hoàn tại kho</h2>
      <p>Sau khi hàng đã được nhận ở Bước 1, mở từng món để phân loại nguyên vẹn, hư hỏng hoặc chưa xác định. Hàng vẫn giữ cách ly cho đến khi có quyết định xử lý.</p>
    </header>
    <div className="wr-lookup">
      <label className="wr-field">Mã đăng ký kiểm nhận
        <input value={input} disabled={busy || frozen} placeholder="Dán mã đăng ký kiểm nhận vào đây" onChange={e => { session.conceal(); reset(); setInput(e.target.value); }} />
        <small>Dùng cùng mã đăng ký kiểm nhận ở Bước 1.</small>
      </label>
      <button type="button" className="admin-primary-button" disabled={busy || wait > 0} onClick={() => { reset(); void session.lookup(input); }}>{busy ? "Đang tra cứu…" : wait > 0 ? `Thử lại sau ${wait} giây` : "Tra cứu để kiểm nhận"}</button>
    </div>
    {state.message && <p className="wr-message" role={["blocked", "uncertain"].includes(state.phase) ? "alert" : "status"}>{state.message}</p>}
    {state.context && <ExaminationSnapshot context={state.context} examination={state.examination} />}
    {inspect && state.phase === "ready" && state.context && <fieldset className="wr-form"><legend>Phân loại tình trạng hàng — tổng phải bằng số lượng thực nhận</legend>
      <div className="wr-count-grid">
        {state.context.goods_receipt.lines.map(l => <fieldset className="wr-line-card" key={l.case_line_id}>
          <legend>{state.context!.approved_lines.find(a => a.case_line_id === l.case_line_id)?.sku} · thực nhận {l.received_quantity}</legend>
          {(["intact", "damaged", "undetermined"] as const).map(field => <label className="wr-field" key={field}>{field === "intact" ? "Nguyên vẹn" : field === "damaged" ? "Hư hỏng" : "Chưa xác định"}
            <input inputMode="numeric" placeholder="0" value={counts[l.case_line_id]?.[field] ?? ""} onChange={e => update(l.case_line_id, field, e.target.value)} />
          </label>)}
          <small>Nhập đủ cả ba ô, kể cả số 0. Tổng ba ô phải bằng {l.received_quantity}.</small>
        </fieldset>)}
      </div>
      <label className="wr-field">Ghi chú kiểm nhận
        <textarea value={reason} placeholder="Ví dụ: 2 hộp nguyên vẹn, 1 hộp móp góc" onChange={e => { setReason(e.target.value); setConfirmed(false); }} />
        <small>Ghi chú nội bộ, tối đa khoảng 1.000 ký tự.</small>
      </label>
      <label className="wr-check"><input type="checkbox" checked={confirmed} onChange={e => setConfirmed(e.target.checked)} /><span>Tôi đã kiểm tra đúng kho, đúng biên nhận và mọi dòng hàng. Đây là kết quả kiểm nhận cuối cùng; hàng vẫn cách ly, chưa quyết định nhập lại kho hay hoàn tiền.</span></label>
      <div className="wr-actions">
        <button type="button" className="admin-primary-button" disabled={!confirmed || wait > 0 || input.trim() !== state.context.registration.request_id} onClick={() => void session.submit(counts, reason, confirmed)}>Ghi nhận kiểm nhận — giữ cách ly</button>
        {!confirmed && <small>Đánh dấu ô xác nhận ở trên để bật nút này.</small>}
      </div>
    </fieldset>}
    {frozen && <div className="wr-actions"><button type="button" className="admin-secondary-button" disabled={busy || wait > 0 || state.retryAllowed === false || !inspect} onClick={() => void session.submit()}>Gửi lại đúng lệnh kiểm nhận trước đó</button></div>}
    {!inspect && <p className="wr-viewonly">Bạn đang ở chế độ <strong>Chỉ xem</strong>. Cần quyền kiểm nhận hàng hoàn tại kho này mới ghi nhận kết quả được — liên hệ quản trị viên nếu cần cấp quyền.</p>}
    <p className="wr-note">Lưu ý: hệ thống không tự gửi lại lệnh kiểm nhận. Nếu trang bị đóng hoặc mất kết nối giữa chừng, hãy tra cứu lại mã đăng ký để đối soát trước khi thao tác tiếp.</p>
  </section>;
}
