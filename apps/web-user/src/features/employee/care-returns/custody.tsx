"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { CustodySession } from "./custody-session";
import type { CustodyProjection, CustodyScope } from "./custody-model";

export function CustodySnapshot({value,scope}:{value:CustodyProjection;scope:CustodyScope}){
  const receipt=value.receipt;
  return <section className="wr-snapshot" aria-label="Kết quả nhận hàng hoàn">
    <p role="status">{receipt?"Đã nhận hàng tại kho — chờ kiểm nhận, chưa phải kiểm nhận đạt.":"Đã có đăng ký; chưa có ghi nhận nhận hàng tại lần tra cứu này. Không kết luận hàng chưa về kho."}</p>
    <p>Hồ sơ: {value.registration.case_id}</p><p>Quyết định: {value.registration.decision_id} · phiên bản {value.registration.decision_version}</p>
    <p>Chuyến hoàn: {value.registration.reverse_shipment_id}</p><p>Mã đăng ký: {value.registration.request_id}</p>
    {receipt && <><p>Phiếu nhận: {receipt.receipt_id}</p><p>Kho: {receipt.warehouse_id}</p><p>Thời điểm nhận: {receipt.received_at}</p>
      <div className="wr-table-wrap"><table className="admin-table"><caption>Số lượng thực nhận theo dòng hàng</caption><thead><tr><th>Dòng hồ sơ</th><th>Được duyệt</th><th>Thực nhận</th><th>Thiếu so với duyệt</th></tr></thead>
        <tbody>{receipt.lines.map(l=><tr key={l.case_line_id}><td>{l.case_line_id}</td><td>{scope.approved[l.case_line_id]}</td><td>{l.received_quantity}</td><td>{scope.approved[l.case_line_id]-l.received_quantity}</td></tr>)}</tbody></table></div></>}
    <p>Thiếu hàng cần đối soát riêng, không tự từ chối hoàn tiền. Kết quả này không xác nhận kiểm nhận đạt, tồn bán được, xử lý hàng hay hoàn tiền.</p>
  </section>;
}
export function CustodyPanel(){
  const {hasPermission,session}=useEmployeeSession();
  if(!hasPermission("RETURN_CASE_VIEW"))return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem tình trạng nhận hàng.</p></section>;
  return <CustodyReader key={session.employee.employeeId} owner={session.employee.employeeId}/>;
}
function CustodyReader({owner}:{owner:string}){
  const [reader]=useState(()=>new CustodySession((...args)=>fetch(...args),owner));
  const state=useSyncExternalStore(reader.subscribe,reader.getSnapshot,reader.getServerSnapshot);
  const [input,setInput]=useState(""); const [now,setNow]=useState(()=>Date.now());
  useEffect(()=>{
    reader.mount();
    const hide=()=>{if(document.visibilityState==="hidden"){reader.clear();setInput("");}};
    const leave=()=>{reader.clear();setInput("");};
    document.addEventListener("visibilitychange",hide);window.addEventListener("pagehide",leave);
    return ()=>{reader.dispose();document.removeEventListener("visibilitychange",hide);window.removeEventListener("pagehide",leave);};
  },[reader]);
  useEffect(()=>{if(!state.retryAt)return;const timer=setInterval(()=>setNow(Date.now()),1000);return ()=>clearInterval(timer);},[state.retryAt]);
  const wait=Math.max(0,Math.ceil(((state.retryAt??0)-now)/1000));
  return <section className="wr-panel" aria-label="Tra cứu nhận hàng hoàn"><header className="wr-panel-head"><span className="wr-eyebrow">Bước 1 · Hàng hoàn</span><h2>Tình trạng nhận hàng hoàn tại kho</h2><p>Chỉ đọc từ kho qua hệ thống chăm sóc khách hàng. Không có thao tác nhận hàng, kiểm nhận, nhập tồn hoặc hoàn tiền.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ nhận hàng <input placeholder="Dán mã vào đây" value={input} onChange={event=>{reader.clear();setInput(event.target.value);}}/></label>
    <button type="button" className="admin-secondary-button" disabled={state.phase==="loading"||wait>0} onClick={()=>void reader.lookup(input.trim())}>Tra cứu / tải lại tình trạng nhận hàng{wait>0?` (${wait}s)`:""}</button>
    </div>
    {state.message&&<p className="wr-message" role={state.phase==="error"?"alert":"status"}>{state.message}</p>}
    {state.value&&state.scope&&<CustodySnapshot value={state.value} scope={state.scope}/>}
    <p className="wr-note">Không tự tải lại; không lưu dữ liệu hồ sơ trong trình duyệt. Đổi hồ sơ hoặc rời trang sẽ xóa kết quả đang xem.</p>
  </section>;
}
