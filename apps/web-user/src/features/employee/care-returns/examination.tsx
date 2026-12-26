"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { ExaminationSession } from "./examination-session";
import type { ExaminationProjection } from "./examination-model";

export function ExaminationSnapshot({value}:{value:ExaminationProjection}){
  const scope=value.approved_scope, observation=value.observation;
  const approved=new Map(scope.lines.map(line=>[line.case_line_id,line]));
  return <section className="wr-snapshot" aria-label="Kết quả kiểm nhận hàng hoàn">
    <p role="status">{observation?"Đã ghi nhận tình trạng hàng — đang cách ly, chờ quyết định xử lý.":"Chưa có kết quả được ghi nhận trong hệ thống ở lần tra cứu này; không kết luận kho chưa kiểm nhận."}</p>
    <p>Hồ sơ: {scope.case_id}</p><p>Quyết định: {scope.decision_id} · phiên bản {scope.decision_version}</p><p>Chuyến hoàn: {scope.reverse_shipment_id}</p>
    {observation&&<><p>Phiếu kiểm nhận: {observation.inspection_id}</p><p>Phiếu nhận hàng: {observation.goods_receipt_id}</p><p>Kho: {observation.warehouse_id}</p><p>Thời điểm ghi nhận: {observation.recorded_at}</p>
      <div className="wr-table-wrap"><table className="admin-table"><caption>Số lượng quan sát — không phải số lượng được hoàn tiền</caption>
        <thead><tr><th>Dòng hàng / mã hàng</th><th>Được duyệt</th><th>Nguyên trạng</th><th>Hư hỏng</th><th>Chưa xác định</th><th>Chênh lệch so với duyệt</th></tr></thead>
        <tbody>{observation.lines.map(line=>{const item=approved.get(line.case_line_id)!;return <tr key={line.case_line_id}><td>{line.case_line_id}<br/>{item.sku}</td><td>{item.approved_quantity}</td><td>{line.intact_quantity}</td><td>{line.damaged_quantity}</td><td>{line.undetermined_quantity}</td><td>{item.approved_quantity-line.intact_quantity-line.damaged_quantity-line.undetermined_quantity}</td></tr>;})}</tbody>
      </table></div></>}
    <p>Nguyên trạng không đồng nghĩa an toàn thực phẩm hoặc kiểm nhận đạt. Kết quả không cho phép nhập tồn bán được, thực thi xử lý hàng hoặc hoàn tiền; chênh lệch phải được đối soát riêng.</p>
  </section>;
}
export function ExaminationPanel(){
  const {hasPermission,session}=useEmployeeSession();
  if(!hasPermission("RETURN_CASE_VIEW"))return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem kết quả kiểm nhận.</p></section>;
  return <ExaminationReader key={session.employee.employeeId} owner={session.employee.employeeId}/>;
}
function ExaminationReader({owner}:{owner:string}){
  const [reader]=useState(()=>new ExaminationSession((...args)=>fetch(...args),owner));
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
  return <section id="examination" className="wr-panel" aria-label="Tra cứu kết quả kiểm nhận"><header className="wr-panel-head"><span className="wr-eyebrow">Bước 2 · Hàng hoàn</span><h2>Kết quả kiểm nhận hàng hoàn</h2><p>Chỉ đọc quan sát đã được kho ghi nhận và hệ thống xác minh; không có thao tác xử lý hàng hay hoàn tiền.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ kiểm nhận <input placeholder="Dán mã vào đây" value={input} onChange={event=>{reader.clear();setInput(event.target.value);}}/></label>
    <button type="button" className="admin-secondary-button" disabled={state.phase==="loading"||wait>0} onClick={()=>void reader.lookup(input.trim())}>Tra cứu / tải lại kết quả kiểm nhận{wait>0?` (${wait}s)`:""}</button>
    </div>
    {state.message&&<p className="wr-message" role={state.phase==="error"?"alert":"status"}>{state.message}</p>}
    {state.value&&<ExaminationSnapshot value={state.value}/>}
    <p className="wr-note">Không tự tải lại hoặc lưu hồ sơ trong trình duyệt. Đổi hồ sơ, đổi nhân viên hoặc rời/ẩn trang sẽ xóa kết quả đang xem.</p>
  </section>;
}
