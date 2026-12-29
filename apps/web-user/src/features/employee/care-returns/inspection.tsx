"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { browserInspectionGuard, InspectionSession, inspectionGuardKey } from "./inspection-session";
import type { InspectionReceipt } from "./inspection-model";

export function InspectionSnapshot({ value }: { value: InspectionReceipt }) {
  return <section className="wr-snapshot" aria-label="Biên nhận đăng ký kiểm nhận"><p role="status">Đã đăng ký kiểm nhận — chưa xác nhận hàng đã về kho hoặc kiểm xong.</p>
    <p>Hồ sơ: {value.case_id}</p><p>Quyết định: {value.decision_id} · phiên bản {value.decision_version}</p>
    <p>Mã đăng ký: {value.request_id}</p><p>Thời điểm: {value.created_at}</p>
    <p>Không xác nhận tồn bán được, xử lý hàng hay hoàn tiền.</p></section>;
}
// Persistent sibling of the case editor; selecting another queue row cannot reset its command.
export function InspectionRegistrationPanel() {
  const { hasPermission } = useEmployeeSession();
  const [session] = useState(() => new InspectionSession({ fetch: (...args) => fetch(...args), guard: browserInspectionGuard(), uuid: () => crypto.randomUUID(), now: () => Date.now() }));
  const state = useSyncExternalStore(session.subscribe, session.getSnapshot, session.getServerSnapshot);
  const [input, setInput] = useState(""); const [confirmed, setConfirmed] = useState(false); const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    session.mount();
    const leave = (event: BeforeUnloadEvent) => { if (session.hasFrozen()) { event.preventDefault(); event.returnValue = ""; } };
    const hide = () => { if (document.visibilityState === "hidden") { session.conceal(); setConfirmed(false); setInput(""); } };
    const pagehide = () => { session.dispose(); setInput(""); setConfirmed(false); };
    const pageshow = (event: PageTransitionEvent) => { if (event.persisted) session.mount(); };
    const storage = (event: StorageEvent) => { if (event.key === inspectionGuardKey || event.key === null) session.observeGuard(); };
    window.addEventListener("beforeunload", leave); window.addEventListener("pagehide", pagehide); window.addEventListener("pageshow", pageshow); window.addEventListener("storage", storage); document.addEventListener("visibilitychange", hide);
    return () => { session.dispose(); window.removeEventListener("beforeunload", leave); window.removeEventListener("pagehide", pagehide); window.removeEventListener("pageshow", pageshow); window.removeEventListener("storage", storage); document.removeEventListener("visibilitychange", hide); };
  }, [session]);
  useEffect(() => { if (!state.retryAt) return; const timer = setInterval(() => setNow(Date.now()), 1000); return () => clearInterval(timer); }, [state.retryAt]);
  if (!hasPermission("RETURN_CASE_VIEW")) return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem đăng ký kiểm nhận.</p></section>;
  const busy = state.phase === "loading" || state.phase === "sending";
  const wait = Math.max(0, Math.ceil(((state.retryAt ?? 0) - now) / 1000));
  const frozen = session.hasFrozen();
  return <section className="wr-panel" aria-label="Đăng ký kiểm nhận hàng hoàn"><header className="wr-panel-head"><span className="wr-eyebrow">Hồ sơ đổi trả · Đăng ký kiểm nhận</span><h2>Đăng ký kiểm nhận hàng hoàn</h2><p>Tra cứu hồ sơ đã duyệt trả hàng và có chuyến hoàn. Không nhập tay quyết định, số lượng, kho nhận hoặc số tiền.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ kiểm nhận <input placeholder="Dán mã vào đây" value={input} disabled={busy || frozen || state.phase === "registered"} onChange={event => { setInput(event.target.value); setConfirmed(false); }} /></label>
    <button type="button" className="admin-secondary-button" disabled={busy || wait > 0} onClick={() => { setConfirmed(false); void session.lookup(input); }}>{busy ? "Đang xử lý…" : "Tra cứu / đối soát đăng ký"}{wait > 0 ? ` (${wait}s)` : ""}</button>
    </div>
    {state.message && <p className="wr-message" role={state.phase === "blocked" || state.phase === "uncertain" ? "alert" : "status"}>{state.message}</p>}
    {state.receipt && <InspectionSnapshot value={state.receipt} />}
    {state.phase === "ready" && state.scope && <section><p>Quyết định đã lưu: {state.scope.decision} · phiên bản {state.scope.version}</p>
      <p>Chuyến hoàn: {state.scope.shipment}</p>
      {hasPermission("RETURN_CASE_REVIEW") && <fieldset className="wr-form"><legend>Đăng ký mới sau xác minh</legend>
        <label className="wr-check"><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />Tôi đã kiểm tra đúng hồ sơ; chưa gửi đăng ký trước đó và không bị mất bản gốc. Kết quả tra cứu 404 không chứng minh chưa từng đăng ký.</label>
        <button type="button" className="admin-primary-button" disabled={!confirmed || input.trim() !== state.scope.id || wait > 0} onClick={() => void session.submit(confirmed)}>Xác nhận đăng ký kiểm nhận</button></fieldset>}</section>}
    {frozen && <section className="wr-snapshot"><p>Bản gốc đang giữ trong bộ nhớ trang. Không rời trang, đổi nhân viên hay tạo yêu cầu khác.</p>
      <button type="button" className="admin-secondary-button" disabled={busy || wait > 0 || state.retryAllowed === false || !hasPermission("RETURN_CASE_REVIEW")} onClick={() => void session.submit()}>Gửi lại đúng đăng ký gốc</button></section>}
    {!hasPermission("RETURN_CASE_REVIEW") && <p className="wr-viewonly">Chỉ xem: cần RETURN_CASE_REVIEW phạm vi GLOBAL để đăng ký.</p>}
    <p>Không tự gửi lại hoặc lưu lệnh/khóa/hồ sơ trong trình duyệt. Chỉ lưu dấu chặn ngẫu nhiên; mất trang cần đối soát thủ công, không xóa dấu để tạo khóa mới. Nhận hàng, kiểm nhận, nhập tồn và hoàn tiền là các bước riêng.</p>
  </section>;
}
