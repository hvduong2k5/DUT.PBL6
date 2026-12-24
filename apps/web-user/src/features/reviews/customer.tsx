"use client";
import { useEffect, useRef, useState } from "react";
import type { OrderLine } from "@/lib/orders/types";
import { Body, Pager, Problem, Retry, Stars, useList, useWriter, type List, type Review } from "./common";
import s from "./reviews.module.css";

type Line={order_line_id:string;sku_code:string;review:Review|null};
const moods=["Chọn số sao","Rất thất vọng","Chưa hài lòng","Bình thường","Hài lòng","Rất hài lòng"];
const root="/api/reviews/";
function FileCard({file,remove,disabled}:{file:File;remove:()=>void;disabled:boolean}){
 const preview=useRef<HTMLImageElement>(null);
 useEffect(()=>{const url=URL.createObjectURL(file);if(preview.current)preview.current.src=url;return()=>URL.revokeObjectURL(url)},[file]);
 return <div><img ref={preview} alt={file.name}/><button type="button" disabled={disabled} aria-label={"Bỏ ảnh "+file.name} onClick={remove}>×</button></div>
}
function Composer({line,name,orderId,done}:{line:Line;name:string;orderId:string;done:()=>void}){
 const review=line.review;
 const [open,setOpen]=useState(false),[stars,rate]=useState(review?.stars??0),[comment,type]=useState(review?.comment??"");
 const [files,attach]=useState<File[]>([]),[busy,setBusy]=useState(false),[error,warn]=useState("");
 const send=useWriter();
 const saved=useRef(new Map<string,string>());
 const [openedAt]=useState(()=>Date.now());
 const canEdit=!review||openedAt-Date.parse(review.created)<30*86400000;
 function choose(next:File[]){
 if(next.length+files.length>5||next.some(f=>!["image/jpeg","image/png","image/webp"].includes(f.type)||!f.size||f.size>10485760)){warn("Chọn tối đa 5 ảnh JPG, PNG hoặc WebP, mỗi ảnh không quá 10 MiB.");return}
 warn("");attach([...files,...next]);
 }
 async function submit(){
 if(!stars||busy)return;
 setBusy(true);warn("");
 try{
 const ids:string[]=[];
 for(const file of files){
 const checksum=Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",await file.arrayBuffer())),x=>x.toString(16).padStart(2,"0")).join("");
 if(ids.includes(saved.current.get(checksum)??""))throw new Error("Bạn đã chọn hai ảnh giống nhau.");
 if(!saved.current.has(checksum)){
 const upload=await send<{url:string;headers:Record<string,string>;id:string}>(root+"uploads",{type:file.type,size:file.size,checksum});
 if(!upload.url.startsWith("https://"))throw new Problem(503);
 const result=await fetch(upload.url,{method:"PUT",headers:upload.headers,body:file,credentials:"omit",redirect:"error",signal:AbortSignal.timeout(60000)});
 if(!result.ok)throw new Error("Ảnh chưa tải lên được. Hãy thử lại hoặc bỏ ảnh để gửi nhận xét.");
 saved.current.set(checksum,upload.id);
 }
 ids.push(saved.current.get(checksum)!);
 }
 if(review)await send(root+"edits",{id:review.id,version:review.version,rating:stars,comment});
 else await send(root+"submissions",{order_id:orderId,order_line_id:line.order_line_id,rating:stars,comment,file_ids:ids});
 setOpen(false);done();
 }catch(e){warn(e instanceof Error&&e.name==="Error"?e.message:"Không gửi được đánh giá. Vui lòng thử lại.")}
 finally{setBusy(false)}
 }
 return <article className={s.entry}><div className={s.split}><div><h3>{name}</h3>{review&&<Stars value={review.stars}/>}</div>
 {!open&&canEdit&&<button className={s.primary} onClick={()=>setOpen(true)}>{review?"Sửa đánh giá":"Viết đánh giá"}</button>}</div>
 {!open&&review&&<>{review.comment&&<p className={s.prose}>{review.comment}</p>}
 {review.state==="HIDDEN"&&<p className={s.note}>Đánh giá đang được ẩn. Liên hệ cửa hàng nếu bạn muốn xem xét lại.</p>}
 {review.photos.length>0&&<small>{review.photos.filter(p=>p.status==="APPROVED").length} ảnh đã duyệt · {review.photos.filter(p=>p.status==="PENDING").length} ảnh chờ duyệt · {review.photos.filter(p=>p.status==="REJECTED").length} ảnh bị từ chối</small>}
 {review.reply&&<blockquote className={s.reply}><strong>Gói Huế</strong><p>{review.reply}</p></blockquote>}</>}
 {open&&<form onSubmit={e=>{e.preventDefault();void submit()}}>
 <fieldset className={s.rating} disabled={busy}><legend>Trải nghiệm của bạn</legend>{[1,2,3,4,5].map(i=><label key={i}><input type="radio" name="rating" value={i} checked={stars===i} aria-label={i+" sao"} onChange={()=>rate(i)}/><span className={stars>=i?s.gold:""} aria-hidden>★</span></label>)}<b>{moods[stars]}</b></fieldset>
 <label className={s.field}>Nhận xét (không bắt buộc)<textarea disabled={busy} maxLength={1000} rows={4} placeholder="Bạn thấy hương vị, độ ngọt hay cách đóng gói thế nào?" value={comment} onChange={e=>type(e.target.value)}/></label>
 <div className={s.split}><small>Không chia sẻ số điện thoại, địa chỉ hoặc thông tin cá nhân.</small><small>{comment.length}/1000</small></div>
 {!review&&<><div className={s.files}>{files.map((file,i)=><FileCard key={i} file={file} disabled={busy} remove={()=>attach(files.filter((_,j)=>j!==i))}/>)}{files.length<5&&<label>＋ Thêm ảnh<input type="file" disabled={busy} multiple accept="image/jpeg,image/png,image/webp" onChange={e=>{choose(Array.from(e.currentTarget.files??[]));e.currentTarget.value=""}}/></label>}</div>
 <small>Ảnh tùy chọn · Tối đa 5 ảnh, mỗi ảnh 10 MiB. Ảnh chỉ hiện sau khi được duyệt.</small></>}
 {error&&<p className={s.error} role="alert">{error}</p>}
 <div className={s.actions}><button type="button" disabled={busy} onClick={()=>setOpen(false)}>Để sau</button><button className={s.primary} disabled={!stars||busy}>{busy?"Đang gửi…":review?"Lưu thay đổi":"Gửi đánh giá"}</button></div></form>}
 </article>
}
export function OrderReviews({orderId,lines}:{orderId:string;lines:OrderLine[]}){
 // Keep sibling drafts mounted but inactive until purchase verification succeeds.
 const {data,error,reload,retained}=useList<{lines:Line[]}>(root+"orders/"+orderId,true);
 const [savedOrder,setSavedOrder]=useState<string>();
 if(error?.status===404||data&&!data.lines.length)return null;
 return <section className={s.box} aria-label="Đánh giá đơn hàng"><span className={s.kicker}>Sau khi nhận hàng</span><h2>Đánh giá thức quà</h2>
 {savedOrder===orderId&&<p role="status" className={s.good}>Đã lưu đánh giá. Cảm ơn bạn đã chia sẻ!</p>}
 {!data&&<Retry error={error} reload={reload}/>}
 <div hidden={!data} inert={!data}>
   {retained?.lines.map((line,i)=><Composer
     key={[orderId,line.order_line_id,line.review?.id,line.review?.version].join("/")}
     line={line} orderId={orderId}
     name={lines.find(l=>l.skuCode===line.sku_code)?.productName??lines[i]?.productName??"Sản phẩm đã mua"}
     done={()=>{setSavedOrder(orderId);reload()}}
   />)}
 </div>
 </section>
}

export function ProductReviews({product,sku}:{product:string;sku?:string|null}){
 const [filter,setFilter]=useState(""),[page,setPage]=useState(1);
 const url=root+"products/"+product+"?page="+page+(sku?"&sku="+encodeURIComponent(sku):"")+(filter?"&"+filter:"");
 const {data,error,reload}=useList<List>(url);
 const [attempt,again]=useState(0);
 useEffect(()=>{if(data&&data.total>=10&&!data.topics.length&&attempt<2){const t=setTimeout(()=>{again(n=>n+1);reload()},4000);return()=>clearTimeout(t)}},[attempt,data,reload]);
 if(error?.status===404)return null;
 const choose=(key:string)=>{setFilter(key);setPage(1)};
 const chip=(key:string,label:string)=><button key={key} aria-pressed={filter===key} onClick={()=>choose(filter===key?"":key)}>{label}</button>;
 return <section className={s.box+" "+s.public} id="danh-gia" aria-label="Đánh giá sản phẩm">
 <div className={s.split}><div><span className={s.kicker}>Lời từ người mua</span><h2>Đánh giá sản phẩm</h2></div>{data&&data.total>0&&<small>{data.total} đánh giá đã xác minh</small>}</div>
 {!data?<Retry error={error} reload={reload}/>:!data.total?<p className={s.note}>Chưa có đánh giá{sku?" cho quy cách này":""}. Sau khi nhận hàng, bạn có thể chia sẻ cảm nhận trong chi tiết đơn.</p>:<>
 <div className={s.overview}><div className={s.score}><b>{data.average?.toFixed(1).replace(".",",")}</b> / 5<Stars value={Math.round(data.average??0)}/></div>
 <div>{[5,4,3,2,1].map(n=><button className={s.bar} key={n} aria-pressed={filter==="rating="+n} onClick={()=>choose("rating="+n)}><span>{n} ★</span><span><i style={{width:(100*data.histogram[n-1]/data.total)+"%"}}/></span><span>{data.histogram[n-1]}</span></button>)}</div>
 {data.topics.length>0&&<aside className={s.summary}><h3>✧ Tóm tắt đánh giá</h3><small>AI nhóm tối đa 100 nhận xét mới nhất cùng chủ đề. Chọn một ý để đọc bài gốc.</small>{data.topics.map(t=>{const k="topic="+encodeURIComponent(t.title);return <button key={k} aria-pressed={filter===k} onClick={()=>choose(filter===k?"":k)}><strong>{t.title}</strong> · {t.people} người<p>{t.detail} ↗</p></button>})}</aside>}</div>
 <div className={s.filters}>{chip("","Tất cả")}{chip("photos=true","Có ảnh")}{[5,4,3,2,1].map(n=>chip("rating="+n,n+" sao"))}</div>
 {data.items.length?data.items.map(item=><article className={s.entry} key={item.id}><Body item={item}/></article>):<p className={s.note}>Không có đánh giá khớp bộ lọc.</p>}
 <Pager page={page} set={setPage} size={data.items.length}/></>}
 </section>
}
