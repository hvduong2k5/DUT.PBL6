import { redirect } from "next/navigation";
import { afterActor,bridge,type Actor,type Ticket } from "./server";
import {Refresh} from "./refresh";
import styles from "./workspace.module.css";

const vnd=new Intl.NumberFormat("vi-VN",{style:"currency",currency:"VND"});
const route=(staff:boolean)=>staff?"/admin/care/returns":"/care/returns";
const errors:Record<string,string>={"401":"Kiểm tra mã xác thực hoặc đăng nhập lại.","403":"Bạn không có quyền thực hiện bước này.","409":"Hồ sơ đã thay đổi. Hãy kiểm tra trạng thái mới trước khi tiếp tục.","422":"Kiểm tra số lượng, ghi chú và điều kiện đổi trả.","503":"Chưa xác nhận được kết quả. Hãy kiểm tra lại hồ sơ trước khi thử lại."};
async function submit(code:string,form:FormData){
 "use server";
 const actor=await afterActor();
 if(!actor) redirect("/hau-mai");
 let status=503;
 try{status=(await bridge(actor,code,form)).status}catch{}
 redirect(route(actor.staff)+"?order="+encodeURIComponent(code)+(status===204?"":"&error="+status));
}
export type Query={order?:string;error?:string};
export async function AfterSales({actor,query={},list=false}:{actor:Actor;query?:Query;list?:boolean}){
 const path=route(actor.staff);
 let data:Ticket|undefined;
 try{
 const res=await bridge(actor,query.order??"");
 if(res.ok)data=await res.json();
 }catch{}
 if(!data)return <main className={styles.wrap}><p role="alert">Không đọc được đơn hàng hoặc bạn không có quyền truy cập.</p><a href={path}>Về danh sách</a></main>;
 const d=data;
 const steps=["Yêu cầu","Xét duyệt","Kiểm hàng",d.exchange?"Gửi hàng mới":"Hoàn tiền","Hoàn tất"];
 const create=d.next==="create";
 return <main className={styles.wrap}>
 <div className={styles.top}><span>GÓI HUẾ &nbsp; / &nbsp; HẬU MÃI · DEMO</span><a href="/hau-mai?view=exit">Thoát chế độ demo</a></div>
 <h1>{list?"Đơn hàng của tôi":"Đổi trả và hoàn tiền"}</h1>
 <p>{d.role} · Đơn thử nghiệm riêng. Không phát sinh thanh toán hoặc vận chuyển thật.</p>
 {!d.orders.length?<article>Chưa có đơn hàng để xử lý.</article>:list?
 <div className={styles.cards}>{d.orders.map(o=><article key={o.code}>
 <div className={styles.top}><strong>{o.code}</strong><span>Đã giao</span></div>
 <p>Mè xửng giòn 500 g × 2<br/>Trà 200 g × 1</p><small>Hạn gửi yêu cầu {o.expires}</small>
 <a className={styles.primary} href={path+"?order="+o.code}>{o.requested?"Theo dõi yêu cầu":"Đổi hoặc trả hàng"}</a></article>)}</div>:
 <>
 <nav aria-label="Danh sách đơn hàng">{!actor.staff&&<a href="/account/orders">Đơn của tôi</a>}{d.orders.map(o=><a key={o.code} aria-current={d.code===o.code?"page":undefined} href={path+"?order="+o.code}>{o.code}</a>)}</nav>
 {query.error&&<p role="alert">{errors[query.error]??errors["503"]}</p>}
 <section><article>
 <small>ĐƠN {d.code} {d.caseCode&&" · "+d.caseCode}</small>
 <h2 data-next={d.next} aria-live="polite">{d.title}</h2>
 <ol>{steps.map((s,i)=><li key={s} data-active={i<=d.phase}>{s}</li>)}</ol>
 {d.handler&&<p>Chờ <strong>{d.handler}</strong> xử lý.</p>}
 {d.note&&<p>Khách hàng · {d.note}</p>}
 {d.question&&<p className={styles.notice}>CSKH cần bổ sung · {d.question}</p>}
 {d.messages.map((m,i)=><p key={i}>Bổ sung · {m}</p>)}
 {d.decision&&<p>CSKH · {d.decision}</p>}
 {d.result&&<p>Kết quả kiểm hàng · {d.result}</p>}
 {d.tracking&&<p className={styles.notice}>Mã vận đơn thay thế · {d.tracking}</p>}
 {d.actions.length>0?<form action={submit.bind(null,d.code)}>
 <input type="hidden" name="key" value={d.key}/><input type="hidden" name="stage" value={d.stamp}/>
 {create&&<><label>Hình thức<select name="kind"><option value="refund">Trả hàng và hoàn tiền</option><option value="exchange">Đổi sản phẩm cùng mã, cùng quy cách</option></select></label>
 <label>Lý do<select name="reason"><option value="DAMAGED">Hàng hư hỏng</option><option value="WRONG_ITEM">Giao sai hàng</option><option value="OTHER">Khác</option></select></label></>}
 {(create||d.next==="decide")&&d.lines.map(l=><label key={l.id} className={styles.qty}>{create?"Số lượng yêu cầu":"Số lượng duyệt"} · {l.name}
 <input type="number" name={l.id} min="0" max={create?l.qty:l.requested} defaultValue={create?0:l.requested} required/></label>)}
 <label>Ghi chú<textarea required maxLength={300} name="note" placeholder="Ghi rõ lý do hoặc kết quả xử lý"/></label>
 {d.otp&&<label>Mã xác thực kế toán<input name="otp" inputMode="numeric" autoComplete="one-time-code" required pattern="[0-9]{6}"/></label>}
 {d.actions.map(a=><button name="action" value={a.id} key={a.id}>{a.label}</button>)}</form>:d.handler&&<Refresh/>}
 </article><aside><h3>{create?"Sản phẩm đã giao":d.exchange?"Đổi cùng mã hàng":"Trả hàng"}</h3>
 {d.lines.map(l=><div key={l.id} className={styles.line}><strong>{l.name}</strong><small>{l.sku}</small>
 <p>{create?l.qty:l.requested} × {vnd.format(l.price)}</p>{d.decision&&<small>Đã duyệt {l.approved} sản phẩm</small>}</div>)}
 {d.exchange?<p className={styles.notice}>Đổi đúng mã đã duyệt. Không thu thêm tiền hoặc hoàn tiền.</p>:d.total>0&&<p>{d.next==="done"?"Đã hoàn":d.decision?"Đã duyệt":"Mức hoàn tối đa"}<b>{vnd.format(d.total)}</b></p>}
 <a href={path+"?order="+d.code}>Cập nhật trạng thái</a></aside></section></>}
 </main>
}
