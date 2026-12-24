"use client";
import { useEffect, useState, useRef } from "react";
import s from "./reviews.module.css";

export type Photo={id:string;status:"APPROVED"|"PENDING"|"REJECTED"};
export type Review={ticket?:{ticketId:string;code:string};id:string;sku:string;stars:number;version:number;comment:string;reply:string;created:string;state:string;photos:Photo[]};
export type Topic={title:string;detail:string;people:number;sources:string[]};
export type List={items:Review[];total:number;average:number|null;histogram:number[];topics:Topic[]};
export const date=(text:string)=>new Date(text).toLocaleDateString("vi-VN",{timeZone:"Asia/Ho_Chi_Minh"});
export function Stars({value}:{value:number}){
 return <span className={s.stars} role="img" aria-label={value+" trên 5 sao"}>{[1,2,3,4,5].map(n=><span key={n} className={value>=n?s.gold:""}>★</span>)}</span>;
}
const messages:Record<number,string>={401:"Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",403:"Bạn chưa có quyền thực hiện thao tác này.",409:"Đánh giá đã thay đổi. Hãy tải lại để xem phiên bản mới.",422:"Kiểm tra số sao, ảnh và nội dung. Vui lòng bỏ thông tin liên hệ khỏi nhận xét."};
export class Problem extends Error {
 constructor(public status:number){super(messages[status]||"Chưa thể kết nối. Vui lòng thử lại.")}
}
export async function request<T>(url:string,signal?:AbortSignal,body?:string,key?:string):Promise<T>{
 const res=await fetch(url,{signal,cache:"no-store",...(body?{method:"POST",body,headers:{"Content-Type":"application/json","Idempotency-Key":key!}}:{})});
 if(!res.ok)throw new Problem(res.status);
 return res.json();
}
export function useWriter(){
 const attempts=useRef(new Map<string,string>());
 return async <T,>(url:string,input:unknown)=>{
 const body=JSON.stringify(input),label=url+body;
 const key=attempts.current.get(label)??crypto.randomUUID();
 attempts.current.set(label,key);
 return request<T>(url,undefined,body,key);
 };
}
export function useList<T>(url:string, keepDrafts=false){
 const [rev,setRev]=useState(0);
 const [state,setState]=useState<{key:string;url:string;data?:T;error?:Problem}>({key:"",url:""});
 const key=url+"#"+rev;
 useEffect(()=>{
   const ctrl=new AbortController();
   request<T>(url,ctrl.signal).then(data=>{
     if(!ctrl.signal.aborted)setState({key,url,data});
   }).catch(e=>{
     if(ctrl.signal.aborted)return;
     const error=e instanceof Problem?e:new Problem(503);
     setState(old=>({
       key,url,error,
       data:keepDrafts && old.url===url && error.status>=500 ? old.data : undefined
     }));
   });
   return ()=>ctrl.abort();
 },[url,key,keepDrafts]);
 return {
   data:state.key===key && !state.error ? state.data : undefined,
   error:state.key===key ? state.error : undefined,
   retained:keepDrafts && state.url===url ? state.data : undefined,
   reload:()=>setRev(x=>x+1)
 };
}
export function Retry({error,reload}:{error?:Problem;reload:()=>void}){
 if(error?.status===404)return null;
 return error?<div role="alert" className={s.note}>{error.message} <button onClick={reload}>Thử lại</button></div>:<p role="status" className={s.note}>Đang tải đánh giá…</p>
}
export function Photos({photos,admin=false}:{photos:Photo[];admin?:boolean}){
 const dialog=useRef<HTMLDialogElement>(null);
 const [preview,setPreview]=useState("");
 const src=(id:string)=>"/api/"+(admin?"admin/":"")+"reviews/photos/"+id;
 if(!photos.length)return null;
 return <div className={s.photos}>{photos.map((p,i)=><button type="button" key={p.id} aria-label={"Phóng to ảnh "+(i+1)} onClick={()=>{setPreview(src(p.id));dialog.current?.showModal()}}><img alt={"Ảnh đánh giá "+(i+1)} loading="lazy" src={src(p.id)}/></button>)}
 <dialog ref={dialog} className={s.viewer} onClick={e=>{if(e.target===e.currentTarget)dialog.current?.close()}}><button type="button" aria-label="Đóng ảnh" onClick={()=>dialog.current?.close()}>×</button>{preview&&<img src={preview} alt="Ảnh sản phẩm do khách gửi"/>}</dialog></div>
}
export function Body({item,admin=false}:{item:Review;admin?:boolean}){
 return <><div className={s.byline}><span className={s.seal} aria-hidden>❖</span><div><strong>Khách hàng ẩn danh</strong><small>✓ Đã mua sản phẩm · {date(item.created)}</small></div><Stars value={item.stars}/></div>
 {item.comment?<p className={s.prose}>{item.comment}</p>:admin?<p className={s.note}>Khách chỉ chấm sao.</p>:null}
 {!admin&&<Photos photos={item.photos}/>}
 {item.reply&&<blockquote className={s.reply}><strong>Phản hồi từ Gói Huế</strong><p>{item.reply}</p></blockquote>}</>
}
export function Pager({page,set,size}:{page:number;set:(p:number)=>void;size:number}){
 if(page===1&&size<10)return null;
 return <nav className={s.actions} aria-label="Trang đánh giá"><button disabled={page===1} onClick={()=>set(page-1)}>← Trước</button><span>Trang {page}</span><button disabled={size<10} onClick={()=>set(page+1)}>Tiếp →</button></nav>
}
