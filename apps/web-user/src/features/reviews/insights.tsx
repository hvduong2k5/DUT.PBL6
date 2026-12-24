"use client";

import {useEffect, useState} from "react";
import {Retry, useList, type Topic} from "./common";
import s from "./reviews.module.css";

type Bucket = {
  start:string; count:number; low:number; average:number|null; minutes:number|null;
  tickets:number; replied:number; histogram:number[];
};
type Insights = {series:Bucket[];topics:Topic[];previous:Topic[];updated:string};
const periods = [["day","Ngày"],["week","Tuần"],["month","Tháng"]];
const number = (v:number)=> v.toLocaleString("vi-VN",{maximumFractionDigits:1});
const percent = (n:number,total:number)=>total ? number(n*100/total)+"%" : "—";
const label = (start:string,month:boolean)=>month?start.slice(5,7)+"/"+start.slice(2,4):start.slice(8)+"/"+start.slice(5,7);

function Report({period,sku}:{period:string;sku:string}){
  const [index,pick]=useState(6);
  const [retry,setRetry]=useState(0);
  const {data,error,reload}=useList<Insights>("/api/admin/reviews/trends?period="+period+"&sku="+encodeURIComponent(sku));
  useEffect(()=>{
    if(!data || index!==6 || retry>=2 || data.series[6].count<10 || data.topics.length)return;
    const timer=setTimeout(()=>{setRetry(v=>v+1);reload()},3500);
    return ()=>clearTimeout(timer);
  },[data,reload,retry,index]);
  if(!data)return <Retry error={error} reload={reload}/>;
  const b=data.series[index],before=data.series[index-1];
  const max=Math.max(1,...data.series.map(d=>d.count));
  const change=b.average!==null&&before?.average!=null ? b.average-before.average : null;
  return <>
    <div className={s.reportGrid}>
      <div>
        <div className={s.split}><strong>Lượt đánh giá công khai</strong><small>Giờ Việt Nam</small></div>
        <div className={s.chart}>
          {data.series.map((d,i)=><button key={d.start} type="button" aria-pressed={i===index} onClick={()=>pick(i)}
            aria-label={label(d.start,period==="month")+" · "+d.count+" đánh giá"}>
            <b>{d.count}</b><i style={{height:Math.max(2,d.count*73/max)}}/><small>{label(d.start,period==="month")}</small>
          </button>)}
        </div>
        <small>{index===6?"Kỳ hiện tại chưa kết thúc":"Kỳ đã kết thúc"} · {period==="day"?"Ngày":"Từ"} {b.start.split("-").reverse().join("/")}</small>
      </div>
      <div>
        <div className={s.split}><strong>Điểm trung bình</strong>
          <small>{change===null?"Chưa đủ dữ liệu so sánh":(change>0?"+":"")+number(change)+" so với kỳ trước"}</small>
        </div>
        <div className={s.reviewScore}><b>{b.average==null?"—":number(b.average)}</b> / 5 ★</div>
        <div className={s.starRow}>{[5,4,3,2,1].map(n=><span key={n}>{n} ★ <b>{b.histogram[n-1]}</b></span>)}</div>
        <small>{b.count?"Tỷ lệ 1–2 sao · "+percent(b.low,b.count):"Chưa có đánh giá trong kỳ"}</small>
      </div>
    </div>
    <div className={s.stats}>
      <span>Đã phản hồi <b>{percent(b.replied,b.count)}</b></span>
      <span>Phản hồi đầu tiên <b>{b.minutes==null?"—":number(b.minutes)+" phút"}</b></span>
      <span>Ticket liên kết <b>{b.tickets}</b></span>
    </div>
    {index===6 && data.topics.length>0 && <section className={s.mentions}>
      <strong>Chủ đề khách nhắc đến</strong>
      <small>AI nhóm tối đa 100 nhận xét mới nhất mỗi kỳ. Số người được tính riêng cho từng chủ đề.</small>
      {data.topics.map(t=>{
        const prior=data.previous.find(p=>p.title===t.title);
        return <div key={t.title}><span><b>{t.title}</b> · {t.people} người</span>
          <span>{t.detail}</span><small>{prior?"Kỳ trước · "+prior.people+" người":"Kỳ trước chưa đủ mẫu"}</small></div>
      })}
    </section>}
  </>;
}
export function Trends({sku}:{sku:string}){
  const [period,set]=useState("week");
  return <section className={s.insights} aria-label="Xu hướng đánh giá">
    <header className={s.split}><div><span className={s.kicker}>{sku||"Tất cả quy cách"}</span><h2>Xu hướng đánh giá</h2></div>
      <div className={s.filters}>{periods.map(([k,title])=><button type="button" key={k} aria-pressed={period===k} onClick={()=>set(k)}>{title}</button>)}</div>
    </header>
    <Report key={period+sku} period={period} sku={sku}/>
  </section>;
}
