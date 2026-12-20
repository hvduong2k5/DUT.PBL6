import { caseIdPattern } from "./model";
import { readInspectionJson } from "./inspection-model";
import { parseExamination, type ExaminationProjection } from "./examination-model";

export interface ExaminationState {phase:"idle"|"loading"|"ready"|"error"; message:string; value?:ExaminationProjection; retryAt?:number}
const initial:ExaminationState = {phase:"idle",message:""};
export class ExaminationSession {
  private state:ExaminationState = initial; private listeners = new Set<()=>void>();
  private epoch = 0; private alive = false; private controller?:AbortController; private retryAt = 0;
  constructor(private readonly fetcher:typeof fetch, private readonly owner:string, private readonly now=()=>Date.now()) {}
  subscribe=(listener:()=>void)=>{this.listeners.add(listener);return ()=>{this.listeners.delete(listener);};};
  getSnapshot=()=>this.state; getServerSnapshot=()=>initial;
  mount(){this.alive=true;}
  private emit(state:ExaminationState){if(this.alive){this.state=state;this.listeners.forEach(fn=>fn());}}
  clear(){this.epoch++;this.controller?.abort();this.controller=undefined;this.emit({...initial,retryAt:this.retryAt});}
  dispose(){this.clear();this.alive=false;this.state=initial;}
  private async actor(signal:AbortSignal){
    const response=await this.fetcher("/api/admin/session",{cache:"no-store",credentials:"include",redirect:"error",signal});
    if(!response.ok){await response.body?.cancel();throw new Error("Session unavailable");}
    const value=await readInspectionJson(response,65536) as {authenticated?:boolean;employee?:{employeeId?:string};permissions?:unknown};
    if(value?.authenticated!==true || !caseIdPattern.test(this.owner) || value.employee?.employeeId!==this.owner || !Array.isArray(value.permissions) || !value.permissions.includes("RETURN_CASE_VIEW")) throw new Error("Employee changed");
  }
  async lookup(id:string){
    if(!this.alive)return;
    this.clear();const epoch=this.epoch;
    if(this.now()<this.retryAt){this.emit({phase:"error",message:"Đang giới hạn yêu cầu; chờ rồi tra cứu lại thủ công.",retryAt:this.retryAt});return;}
    if(!caseIdPattern.test(id)){this.emit({phase:"error",message:"Nhập mã hồ sơ UUID hợp lệ."});return;}
    const controller=new AbortController();this.controller=controller;
    const signal=AbortSignal.any([controller.signal,AbortSignal.timeout(15000)]);
    const current=()=>this.alive && epoch===this.epoch && !controller.signal.aborted;
    this.emit({phase:"loading",message:"Đang xác minh phiên và đọc kết quả kiểm nhận…"});
    try{
      await this.actor(signal); if(!current())return; signal.throwIfAborted();
      const response=await this.fetcher(`/api/admin/care-returns/cases/${id}/examination`,{cache:"no-store",credentials:"include",redirect:"error",signal});
      signal.throwIfAborted();
      if(!response.ok){
        await response.body?.cancel();
        const retry=response.headers.get("retry-after");
        if(current() && retry && /^[0-9]{1,6}$/u.test(retry))this.retryAt=this.now()+Number(retry)*1000;
        const message=response.status===404?"Chưa có dữ liệu hoặc tính năng chưa bật; không kết luận hàng chưa được kiểm nhận.":response.status===401||response.status===403?"Phiên hoặc quyền xem không còn hợp lệ; đăng nhập và kiểm tra quyền trước khi tra cứu lại.":response.status===429?"Đang giới hạn yêu cầu; chờ rồi tra cứu lại thủ công.":"Chưa xác minh được kết quả kiểm nhận; không suy luận xử lý hàng hoặc hoàn tiền.";
        if(current())this.emit({phase:"error",message,retryAt:this.retryAt});return;
      }
      if(response.status!==200){await response.body?.cancel();throw new Error("Unexpected status");}
      const value=parseExamination(await readInspectionJson(response,131072),id);
      if(!current())return;
      signal.throwIfAborted();
      await this.actor(signal);
      signal.throwIfAborted();
      if(current())this.emit({phase:"ready",message:"Kết quả tại lần tra cứu này; không tự cập nhật hay thực thi nghiệp vụ.",value});
    }catch{if(current())this.emit({phase:"error",message:"Không xác minh được phiên hoặc phản hồi; tra cứu lại thủ công, không dùng kết quả cũ.",retryAt:this.retryAt});}
  }
}
