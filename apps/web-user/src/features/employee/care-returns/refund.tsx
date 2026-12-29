"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { RefundSession } from "./refund-session";
import type { RefundProjection, RefundStatus } from "./refund-model";

export const refundLabels: Record<RefundStatus, string> = {
  NOT_REQUIRED: "Không cần hoàn tiền", PENDING_APPROVAL: "Chờ Finance phê duyệt", APPROVED: "Đã duyệt, chờ gửi yêu cầu",
  REQUESTED: "Đã gửi yêu cầu cho Order", PROCESSING: "Đang xử lý", SUCCEEDED: "Đã hoàn tiền", FAILED: "Hoàn tiền thất bại",
};
export function RefundSnapshot({value}:{value:RefundProjection}){
  const money=new Intl.NumberFormat("vi-VN").format(value.amount_minor);
  return <section className="wr-snapshot" aria-label="Trạng thái hoàn tiền">
    <p role="status">{refundLabels[value.status]}</p>
    <p>Hồ sơ: {value.case_id}</p><p>Quyết định: {value.decision_id}</p>
    <p>Số tiền theo quyết định: {money} {value.currency} · Số lần gửi: {value.attempts}</p>
    {value.order_refund_id&&<p>Mã hoàn tiền bên Order: {value.order_refund_id}</p>}
    {value.failure_code&&<p role="alert">Mã lỗi: {value.failure_code}</p>}
    {value.requested_at&&<p>Gửi yêu cầu lúc: {value.requested_at}</p>}{value.completed_at&&<p>Hoàn tất lúc: {value.completed_at}</p>}
    <div className="wr-table-wrap"><table className="admin-table"><caption>Lịch sử trạng thái</caption><thead><tr><th>Từ</th><th>Sang</th><th>Thời điểm</th></tr></thead>
      <tbody>{value.history.map((h,i)=><tr key={i}><td>{h.from?refundLabels[h.from]:"—"}</td><td>{refundLabels[h.to]}</td><td>{h.created_at}</td></tr>)}</tbody></table></div>
    <p>Hệ thống chỉ theo dõi; bộ phận đơn hàng và tài chính mới thực hiện chuyển tiền. Màn hình này không có thao tác hoàn tiền và không chứa thông tin ngân hàng của khách.</p>
  </section>;
}
export function RefundPanel(){
  const {hasPermission,session}=useEmployeeSession();
  if(!hasPermission("RETURN_CASE_VIEW"))return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem trạng thái hoàn tiền.</p></section>;
  return <RefundReader key={session.employee.employeeId} owner={session.employee.employeeId}/>;
}
function RefundReader({owner}:{owner:string}){
  const [reader]=useState(()=>new RefundSession((...args)=>fetch(...args),owner));
  const state=useSyncExternalStore(reader.subscribe,reader.getSnapshot,reader.getServerSnapshot);
  const [input,setInput]=useState("");const [now,setNow]=useState(()=>Date.now());
  useEffect(()=>{
    reader.mount();
    const leave=()=>{reader.clear();setInput("");};
    const hide=()=>{if(document.visibilityState==="hidden")leave();};
    document.addEventListener("visibilitychange",hide);window.addEventListener("pagehide",leave);
    return ()=>{reader.dispose();document.removeEventListener("visibilitychange",hide);window.removeEventListener("pagehide",leave);};
  },[reader]);
  useEffect(()=>{if(!state.retryAt)return;const timer=setInterval(()=>setNow(Date.now()),1000);return ()=>clearInterval(timer);},[state.retryAt]);
  const wait=Math.max(0,Math.ceil(((state.retryAt??0)-now)/1000));
  return <section id="refund" className="wr-panel" aria-label="Tra cứu trạng thái hoàn tiền"><header className="wr-panel-head"><span className="wr-eyebrow">Hồ sơ đổi trả · Hoàn tiền</span><h2>Trạng thái hoàn tiền của hồ sơ đổi trả</h2><p>Chỉ đọc nghĩa vụ hoàn tiền đã ghi nhận và trạng thái đơn hàng báo về.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ <input placeholder="Dán mã vào đây" value={input} onChange={event=>{reader.clear();setInput(event.target.value);}}/></label>
    <button type="button" className="admin-secondary-button" disabled={state.phase==="loading"||wait>0} onClick={()=>void reader.lookup(input.trim())}>Tra cứu / tải lại trạng thái hoàn tiền{wait>0?` (${wait}s)`:""}</button>
    </div>
    {state.message&&<p className="wr-message" role={state.phase==="error"?"alert":"status"}>{state.message}</p>}
    {state.value&&<RefundSnapshot value={state.value}/>}
    <p className="wr-note">Không tự tải lại hoặc lưu hồ sơ trong trình duyệt. Đổi hồ sơ, đổi nhân viên hoặc rời/ẩn trang sẽ xóa kết quả đang xem.</p>
  </section>;
}
