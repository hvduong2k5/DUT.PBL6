"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { ReplacementDesk } from "./replacements";
import Link from "next/link";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { ReturnGoodsWorkbench, GoodsSnapshot } from "../return-goods/workbench";
import { browserExaminationGuard, ExaminationSession, examinationGuardKey } from "./session";
import type { Examination, ExaminationContext, ExaminationCounts } from "./model";
import styles from "../care-returns/workspace.module.css";

export function ReturnExaminationLink() {
  const { hasPermission } = useEmployeeSession();
  return hasPermission("RETURN_GOODS_INSPECTION_VIEW") ? <Link className="warehouse-return-card" href="/admin/work/warehouse/returns#examination"><span>Bước 2 · Hàng hoàn</span><strong>Kiểm nhận hàng hoàn — chờ xử lý</strong><small>Kiểm tra tình trạng hàng đã nhận để nhập lại kho, cách ly hoặc hủy.</small><b>Mở danh sách kiểm nhận ›</b></Link> : null;
}
export function ReturnWarehouseReturns({ receiving, examinations, replacements }: { receiving: boolean; examinations: boolean; replacements?: boolean }) {
  const { hasPermission } = useEmployeeSession();
  const receive = receiving && hasPermission("RETURN_GOODS_VIEW"), inspect = examinations && hasPermission("RETURN_GOODS_INSPECTION_VIEW");
  const issue = replacements && hasPermission("RETURN_REPLACEMENT_ISSUE");
  if (!receive && !inspect && !issue) return <p role="alert">Cần quyền nhận hàng hoặc kiểm nhận đúng kho cho tính năng đã bật.</p>;
  return <>{issue && <ReplacementDesk />}{receive && <ReturnGoodsWorkbench />}{inspect && <ReturnExaminationWorkbench />}</>;
}
export function ExaminationSnapshot({ context, examination }: { context: ExaminationContext; examination?: Examination }) {
  return <><GoodsSnapshot context={{ ...context, contract_version: "inventory-return-goods-context.v1", receipt: context.goods_receipt }} receipt={context.goods_receipt} />
    {examination && <section aria-label="Kết quả kiểm nhận hàng hoàn"><p>Kết quả: {examination.inspection_id} · {examination.recorded_at}</p>
      <p>RECORDED_PENDING_DISPOSITION / QUARANTINE — chờ xử lý hàng, không phải kiểm nhận đạt.</p>
      <div className={styles.scroll}><table><caption>Quan sát thực tế bất biến</caption><thead><tr><th>Dòng hồ sơ</th><th>Nguyên vẹn</th><th>Hư hỏng</th><th>Chưa xác định</th></tr></thead>
        <tbody>{examination.lines.map(l => <tr key={l.case_line_id}><td>{l.case_line_id}</td><td>{l.intact_quantity}</td><td>{l.damaged_quantity}</td><td>{l.undetermined_quantity}</td></tr>)}</tbody></table></div></section>}
    <p>Nguyên vẹn chỉ là quan sát vật lý, không xác nhận an toàn thực phẩm, nhập lại tồn bán được hay quyền hoàn tiền. Không sửa biên nhận nhận hàng cũ.</p></>;
}
export function ReturnExaminationWorkbench() {
  const { session, hasPermission } = useEmployeeSession();
  if (!hasPermission("RETURN_GOODS_INSPECTION_VIEW")) return <p role="alert">Cần RETURN_GOODS_INSPECTION_VIEW đúng kho để xem kiểm nhận.</p>;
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
  return <section id="examination" className={styles.workspace} aria-label="Workbench kiểm nhận hàng hoàn"><h1>Kiểm nhận hàng hoàn tại kho</h1>
    <p>Chỉ ghi nhận quan sát sau khi có biên nhận thực nhận. Quyền kiểm nhận riêng được Identity và Inventory kiểm tra đúng kho.</p>
    <label>Mã đăng ký kiểm nhận (request ID) <input value={input} disabled={busy || frozen} onChange={e => { session.conceal(); reset(); setInput(e.target.value); }} /></label>
    <button disabled={busy || wait > 0} onClick={() => { reset(); void session.lookup(input); }}>Tra cứu kiểm nhận / đối soát{wait > 0 ? ` (${wait}s)` : ""}</button>
    {state.message && <p role={["blocked", "uncertain"].includes(state.phase) ? "alert" : "status"}>{state.message}</p>}
    {state.context && <ExaminationSnapshot context={state.context} examination={state.examination} />}
    {inspect && state.phase === "ready" && state.context && <fieldset><legend>Phân loại thực tế — tổng phải bằng thực nhận</legend>
      {state.context.goods_receipt.lines.map(l => <fieldset key={l.case_line_id}><legend>{state.context!.approved_lines.find(a => a.case_line_id === l.case_line_id)?.sku} · {l.case_line_id} · Thực nhận: {l.received_quantity}</legend>
        {(["intact", "damaged", "undetermined"] as const).map(field => <label key={field}>{field === "intact" ? "Nguyên vẹn" : field === "damaged" ? "Hư hỏng" : "Chưa xác định"}<input inputMode="numeric" value={counts[l.case_line_id]?.[field] ?? ""} onChange={e => update(l.case_line_id, field, e.target.value)} /></label>)}</fieldset>)}
      <label>Lý do kiểm nhận (riêng tư, tối đa 1000 byte UTF-8) <textarea value={reason} onChange={e => { setReason(e.target.value); setConfirmed(false); }} /></label>
      <label><input type="checkbox" checked={confirmed} onChange={e => setConfirmed(e.target.checked)} />Tôi đã kiểm tra đúng kho/biên nhận và mọi dòng, gồm số 0 khi thiếu; chưa từng gửi lệnh cho biên nhận này và không có lệnh mất bản gốc cần đối soát. Đây là quan sát cuối cùng, chưa phê duyệt xử lý hàng hay hoàn tiền.</label>
      <button disabled={!confirmed || wait > 0 || input.trim() !== state.context.registration.request_id} onClick={() => void session.submit(counts, reason, confirmed)}>Ghi nhận kiểm nhận — giữ cách ly</button></fieldset>}
    {frozen && <button disabled={busy || wait > 0 || state.retryAllowed === false || !inspect} onClick={() => void session.submit()}>Gửi lại đúng lệnh kiểm nhận gốc</button>}
    {!inspect && <p>Chỉ xem; cần RETURN_GOODS_INSPECT cùng phạm vi kho để ghi nhận.</p>}
    <p>Không tự gửi lại. Lệnh gốc chỉ ở bộ nhớ; lưu trữ trình duyệt chỉ có dấu chặn ngẫu nhiên. Mất bản gốc phải đối soát, không xóa dấu hay tạo khóa mới. Tra cứu không xác minh được lý do/khóa gốc.</p>
  </section>;
}
