"use client";
import {useState} from "react";
import {useEmployeeSession} from "@/components/auth/employee-session-provider";
import {Body,Photos,Pager,Retry,useList,useWriter,type Review} from "./common";
import {Trends} from "./insights";
import s from "./reviews.module.css";

type Inbox={count:number;low:number;pending:number;unanswered:number;items:Review[]};
const root="/api/admin/reviews/";
const labels={REPLY:"Phản hồi",HIDE:"Ẩn đánh giá",RESTORE:"Khôi phục",APPROVE_PHOTO:"Duyệt ảnh",REJECT_PHOTO:"Từ chối ảnh"};
type Action=keyof typeof labels;
function Card({item,refresh}:{item:Review;refresh:()=>void}){
 const {session}=useEmployeeSession();
 const may=(code:string)=>session.permissionGrants?.some(g=>g.permissionCode===code&&g.scopeType==="GLOBAL"&&!g.scopeId);
 const [action,choose]=useState<Action>(),[photo,pick]=useState(""),[text,type]=useState(""),[busy,setBusy]=useState(false),[error,warn]=useState("");
 const write=useWriter();
 const [linking,setLinking]=useState(false),[code,setCode]=useState("");
 const linkAllowed=may("REVIEW_REPLY")&&may("TICKET_QUEUE_VIEW")&&may("TICKET_CLAIM");
 async function link(){
  if(!linkAllowed||busy)return;
  setBusy(true);warn("");
  try{await write(root+"tickets",{id:item.id,version:item.version,code:code.trim()});setLinking(false);refresh()}
  catch{warn("Chưa liên kết được. Kiểm tra mã ticket, khách hàng và đơn hàng rồi thử lại.")}
  finally{setBusy(false)}
 }
 function start(a:Action,id=""){choose(a);pick(id);warn("");type(a==="REPLY"?item.reply:a==="APPROVE_PHOTO"?"Ảnh sản phẩm phù hợp, không lộ thông tin cá nhân.":"")}
 async function save(){
 if(!action||!text.trim()||busy)return;
 setBusy(true);warn("");
 try{await write(root+"actions",{id:item.id,version:item.version,action,text,photo_id:photo||undefined});choose(undefined);refresh()}
 catch(e){warn(e instanceof Error?e.message:"Hãy thử lại.")}
 finally{setBusy(false)}
 }
 const hidden=item.state==="HIDDEN";
 return <article className={s.adminCard}>
 <div className={s.split}><span className={s.kicker}>Quy cách · {item.sku}</span><span className={hidden?s.warn:s.good}>{hidden?"Đã ẩn":item.reply?"Đã phản hồi":"Chưa phản hồi"}</span></div>
 <Body item={item} admin/>
 {may("REVIEW_PHOTO_MODERATE")&&item.photos.map(p=><div className={s.photoLine} key={p.id}>
 <Photos photos={[p]} admin/>
 {p.status==="PENDING"?<div className={s.actions}><button disabled={busy} onClick={()=>start("APPROVE_PHOTO",p.id)}>Duyệt ảnh</button><button disabled={busy} onClick={()=>start("REJECT_PHOTO",p.id)}>Từ chối ảnh</button></div>:<small>{p.status==="APPROVED"?"Ảnh đã duyệt":"Ảnh bị từ chối"}</small>}</div>)}
 {linking?<form className={s.ticket} onSubmit={e=>{e.preventDefault();void link()}}>
 <label className={s.field}>Chuyển cho bộ phận chăm sóc khách hàng
 <input type="text" placeholder="Mã ticket có sẵn (nếu có)" value={code} maxLength={40} onChange={e=>setCode(e.target.value)} disabled={busy}/></label>
 <p>Để trống để tạo ticket hỗ trợ cho người mua. Ticket có sẵn phải thuộc cùng khách và đơn hàng.</p>
 {error&&<p role="alert" className={s.error}>{error}</p>}
 <div className={s.actions}><button type="button" disabled={busy} onClick={()=>setLinking(false)}>Hủy</button>
 <button className={s.primary} disabled={busy}>{busy?"Đang lưu…":code.trim()?"Xác nhận liên kết":"Tạo ticket hỗ trợ"}</button></div>
 </form>:!action?<div className={s.actions}>
 {item.ticket?<a href={"/admin/support/tickets?ticket="+encodeURIComponent(item.ticket.ticketId)}>Mở ticket hỗ trợ ↗</a>:!hidden&&linkAllowed&&<button onClick={()=>{warn("");setLinking(true)}}>Liên kết ticket</button>}
 {may("REVIEW_MODERATE")&&<button onClick={()=>start(hidden?"RESTORE":"HIDE")}>{hidden?"Khôi phục":"Ẩn đánh giá"}</button>}
 {!hidden&&may("REVIEW_REPLY")&&<button className={s.primary} onClick={()=>start("REPLY")}>{item.reply?"Sửa phản hồi":"Phản hồi"}</button>}</div>:
 <form onSubmit={e=>{e.preventDefault();void save()}}>
 {photo&&<Photos photos={item.photos.filter(p=>p.id===photo)} admin/>}
 <label className={s.field}>{action==="REPLY"?"Phản hồi công khai của Gói Huế":"Lý do · "+labels[action]}<textarea rows={3} maxLength={1000} required autoFocus value={text} disabled={busy} onChange={e=>type(e.target.value)} placeholder={action==="REPLY"?"Cảm ơn khách và giải đáp ý kiến…":"Ghi lý do để lưu vào lịch sử"}/></label>
 {error&&<p className={s.error} role="alert">{error}</p>}
 <div className={s.actions}><button type="button" disabled={busy} onClick={()=>choose(undefined)}>Hủy</button><button className={s.primary} disabled={busy||!text.trim()}>{busy?"Đang lưu…":action==="REPLY"?"Gửi phản hồi":labels[action]}</button></div>
 </form>}
 </article>
}
export function ReviewDesk(){
 const [revision,bump]=useState(0);
 const [filter,select]=useState(""),[page,set]=useState(1),[sku,find]=useState(""),[notice,announce]=useState("");
 const {data,error,reload}=useList<Inbox>(root+"inbox?page="+page+"&filter="+filter+"&sku="+encodeURIComponent(sku));
 const tabs=[["","Tất cả"],["unanswered","Cần phản hồi"],["low","1–2 sao"],["pending","Duyệt ảnh"],["hidden","Đã ẩn"]];
 return <main className={s.desk}>
 <header className={s.split}><div><span className={s.kicker}>Chăm sóc khách hàng</span><h1>Đánh giá sản phẩm</h1></div><button type="button" onClick={()=>{announce("");bump(v=>v+1);reload()}}>Làm mới</button></header>
 <div className={s.metrics}>{["Đánh giá","Cần phản hồi","Từ 1–2 sao","Bài chờ duyệt ảnh"].map((name,i)=><button key={name} aria-pressed={filter===tabs[i][0]} onClick={()=>{select(tabs[i][0]);set(1);announce("")}}><span>{name}</span><b>{data?[data.count,data.unanswered,data.low,data.pending][i]:"–"}</b></button>)}</div>
 <div className={s.split}><div className={s.filters}>{tabs.map(([k,name])=><button key={k} aria-pressed={filter===k} onClick={()=>{select(k);set(1);announce("")}}>{name}</button>)}</div>
 <form className={s.search} onSubmit={e=>{e.preventDefault();find(String(new FormData(e.currentTarget).get("sku")).trim());set(1)}}><input name="sku" aria-label="Lọc theo mã quy cách" placeholder="Mã quy cách" type="search" maxLength={64} onChange={e=>{if(!e.target.value){find("");set(1)}}}/><button>Tìm</button></form></div>
 <Trends sku={sku} key={revision}/>
 {notice&&<p role="status" className={s.good}>{notice}</p>}
 {!data?<Retry error={error} reload={reload}/>:<>{data.items.length===0?<section className={s.empty}><span aria-hidden>☆</span><h2>Chưa có đánh giá phù hợp</h2><p>{filter||sku?"Chọn bộ lọc khác để xem thêm đánh giá.":"Nhận xét của khách sau khi nhận hàng sẽ xuất hiện ở đây."}</p></section>:data.items.map(item=><Card item={item} key={item.id} refresh={()=>{announce("Đã lưu thay đổi.");bump(v=>v+1);reload()}}/>)}<Pager page={page} set={set} size={data.items.length}/></>}
 </main>
}
