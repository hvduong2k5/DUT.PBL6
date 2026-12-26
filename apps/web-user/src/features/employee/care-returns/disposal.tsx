"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { DisposalSession } from "./disposal-session";
import type { DisposalProjection } from "./disposal-model";

export function DisposalSnapshot({value}:{value:DisposalProjection}){
  return <section className="wr-snapshot" aria-label="Tiến độ xử lý hàng hoàn">
    <p role="status">{value.completions.length?"Kho đã xác nhận hoàn tất xử lý vật lý (tiêu huỷ) cho các lần dưới đây.":"Chưa ghi nhận xác nhận xử lý hàng trong hệ thống ở lần tra cứu này; không kết luận hàng chưa được xử lý."}</p>
    <p>Hồ sơ: {value.case_id}</p>
    {value.completions.map(c=><div key={c.proposal_id} className="wr-table-wrap"><table className="admin-table"><caption>Phương án {c.proposal_id} · phiếu kiểm nhận {c.inspection_id} · lần {c.revision}</caption>
      <thead><tr><th>Dòng hàng</th><th>Số lượng đã xử lý</th></tr></thead>
      <tbody>{c.lines.map(l=><tr key={l.case_line_id}><td>{l.case_line_id}</td><td>{l.quantity}</td></tr>)}</tbody></table>
      <p>Thời điểm kho xác nhận: {c.occurred_at} · Hệ thống ghi nhận: {c.observed_at}</p></div>)}
    <p>Đây là xác nhận của kho, không phải thay đổi tồn kho, quyết định hoàn tiền hay kết luận an toàn thực phẩm. Hoàn tiền không phụ thuộc vào việc tiêu huỷ hàng.</p>
  </section>;
}
export function DisposalPanel(){
  const {hasPermission,session}=useEmployeeSession();
  if(!hasPermission("RETURN_CASE_VIEW"))return <section className="wr-panel"><p className="wr-message" role="alert">Không đủ quyền xem tiến độ xử lý hàng.</p></section>;
  return <DisposalReader key={session.employee.employeeId} owner={session.employee.employeeId}/>;
}
function DisposalReader({owner}:{owner:string}){
  const [reader]=useState(()=>new DisposalSession((...args)=>fetch(...args),owner));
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
  return <section id="disposal" className="wr-panel" aria-label="Tra cứu tiến độ xử lý hàng"><header className="wr-panel-head"><span className="wr-eyebrow">Hồ sơ đổi trả · Xử lý hàng</span><h2>Tiến độ xử lý hàng hoàn</h2><p>Chỉ đọc xác nhận xử lý hàng do kho ghi nhận và hệ thống xác minh; không có thao tác xử lý hàng hay hoàn tiền.</p></header>
    <div className="wr-lookup">
    <label className="wr-field">Mã hồ sơ <input placeholder="Dán mã vào đây" value={input} onChange={event=>{reader.clear();setInput(event.target.value);}}/></label>
    <button type="button" className="admin-secondary-button" disabled={state.phase==="loading"||wait>0} onClick={()=>void reader.lookup(input.trim())}>Tra cứu / tải lại tiến độ xử lý hàng{wait>0?` (${wait}s)`:""}</button>
    </div>
    {state.message&&<p className="wr-message" role={state.phase==="error"?"alert":"status"}>{state.message}</p>}
    {state.value&&<DisposalSnapshot value={state.value}/>}
    <p className="wr-note">Không tự tải lại hoặc lưu hồ sơ trong trình duyệt. Đổi hồ sơ, đổi nhân viên hoặc rời/ẩn trang sẽ xóa kết quả đang xem.</p>
  </section>;
}
