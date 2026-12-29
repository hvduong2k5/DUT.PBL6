import { caseIdPattern } from "./model";
import { readInspectionJson } from "./inspection-model";
import { custodyScope, parseCustody, type CustodyProjection, type CustodyScope } from "./custody-model";

export interface CustodyState { phase:"idle"|"loading"|"ready"|"error"; message:string; value?:CustodyProjection; scope?:CustodyScope; retryAt?:number }
const initial:CustodyState={phase:"idle",message:""};
export class CustodySession {
  private state:CustodyState=initial; private listeners=new Set<()=>void>(); private epoch=0; private alive=false;
  private controller?:AbortController; private retryAt=0;
  constructor(private readonly fetcher:typeof fetch,private readonly owner:string,private readonly now=()=>Date.now()){}
  subscribe=(fn:()=>void)=>{this.listeners.add(fn); return ()=>{this.listeners.delete(fn);};};
  getSnapshot=()=>this.state; getServerSnapshot=()=>initial;
  mount(){this.alive=true;}
  private emit(state:CustodyState){if(this.alive){this.state=state;this.listeners.forEach(fn=>fn());}}
  clear(){this.epoch++;this.controller?.abort();this.controller=undefined;this.emit({...initial,retryAt:this.retryAt});}
  dispose(){this.clear();this.alive=false;this.state=initial;}
  private async actor(signal:AbortSignal){
    const response=await this.fetcher("/api/admin/session",{cache:"no-store",credentials:"include",redirect:"error",signal});
    if(!response.ok){await response.body?.cancel();throw new Error();}
    const s=await readInspectionJson(response,65536) as {authenticated?:boolean;employee?:{employeeId?:string};permissions?:unknown};
    if(s?.authenticated!==true || !caseIdPattern.test(this.owner) || s.employee?.employeeId!==this.owner || !Array.isArray(s.permissions) || !s.permissions.includes("RETURN_CASE_VIEW")) throw new Error();
  }
  async lookup(id:string){
    if(!this.alive)return;
    this.clear(); const epoch=this.epoch;
    if(this.now()<this.retryAt){this.emit({phase:"error",message:"Đang giới hạn yêu cầu. Chờ rồi tra cứu lại thủ công.",retryAt:this.retryAt});return;}
    if(!caseIdPattern.test(id)){this.emit({phase:"error",message:"Nhập mã hồ sơ UUID hợp lệ."});return;}
    const controller=new AbortController();this.controller=controller;
    const signal=AbortSignal.any([controller.signal,AbortSignal.timeout(15000)]);
    const current=()=>this.alive && epoch===this.epoch && !controller.signal.aborted;
    this.emit({phase:"loading",message:"Đang đọc tình trạng nhận hàng…"});
    try{
      await this.actor(signal);
      const detail=await this.fetcher(`/api/admin/care-returns/cases/${id}`,{cache:"no-store",credentials:"include",redirect:"error",signal});
      if(!detail.ok){await detail.body?.cancel();throw new Error();}
      const scope=custodyScope(await readInspectionJson(detail,1<<20),id);
      const response=await this.fetcher(`/api/admin/care-returns/cases/${id}/custody`,{cache:"no-store",credentials:"include",redirect:"error",signal});
      if(!response.ok){
        await response.body?.cancel();
        const retry=response.headers.get("retry-after");
        if(current() && retry && /^[0-9]{1,6}$/u.test(retry))this.retryAt=this.now()+Number(retry)*1000;
        const message=response.status===404?"Chưa có dữ liệu hoặc tính năng chưa bật. Không kết luận hàng chưa về kho.":response.status===401||response.status===403?"Phiên hoặc quyền xem không còn hợp lệ. Đăng nhập và kiểm tra quyền trước khi tra cứu lại.":response.status===429?"Đang giới hạn yêu cầu. Chờ rồi tra cứu lại thủ công.":"Chưa đọc được tình trạng nhận hàng. Không suy luận kiểm nhận hoặc hoàn tiền.";
        if(current())this.emit({phase:"error",message,retryAt:this.retryAt});return;
      }
      const value=parseCustody(await readInspectionJson(response,16384),id,scope);
      await this.actor(signal); // Do not display a response after an employee/session switch.
      if(current())this.emit({phase:"ready",message:"Kết quả tại lần tra cứu này; không tự cập nhật hoặc thực thi nghiệp vụ.",value,scope});
    }catch{if(current())this.emit({phase:"error",message:"Không xác minh được phiên, hồ sơ hoặc phản hồi. Tra cứu lại thủ công; không suy luận kết quả.",retryAt:this.retryAt});}
  }
}
