"use client";
import { useEffect } from "react";
import { useRouter } from "next/navigation";
export function Refresh(){
 const router=useRouter();
 useEffect(()=>{const tick=setInterval(()=>{if(document.visibilityState==="visible")router.refresh()},10000);return ()=>clearInterval(tick)},[router]);
 return <small>Tự cập nhật mỗi 10 giây khi đang mở trang.</small>
}
