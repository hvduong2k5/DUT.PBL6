import "server-only";
import { cookies } from "next/headers";
import { verifiedAccess } from "@/lib/auth/oidc";
import { parseIdentityProfile } from "@/lib/auth/identity";
import { ACCESS_TOKEN_COOKIE } from "@/lib/auth/server-credential";

const grants: Record<string,string> = {
 buyer:"request", other:"other", care:"review", lead:"decide", exception:"waive",
 warehouse:"inspect", approver:"approve", accounting:"execute", control:"verify"
};
export type Actor = {id:string; role:string; staff:boolean};
export async function afterActor():Promise<Actor|null>{
 const { AFTERSALES_QA_IDS:ids, AFTERSALES_QA_SCOPE:scope, IDENTITY_UPSTREAM_URL:base }=process.env;
 if(!ids||!scope||!base||!process.env.AFTERSALES_QA_KEY)return null;
 const jar=await cookies();
 if(jar.get("pbl_after_demo")?.value!=="1")return null;
 const raw=jar.get(ACCESS_TOKEN_COOKIE)?.value;
 if(!raw)return null;
 try{
 const claims=await verifiedAccess(raw);
 const id=String(claims.user_id);
 const role=JSON.parse(ids)[id];
 if(!Object.hasOwn(grants,role))return null;
 const staff=role!=="buyer"&&role!=="other";
 const code="qa.aftersales."+grants[role];
 const required=code+"#WAREHOUSE#"+scope;
 if(!Array.isArray(claims.permission_grants)||!claims.permission_grants.includes(required))return null;
 const response=await fetch(base.replace(/\/$/,"")+"/users/me",{headers:{Authorization:"Bearer "+raw},cache:"no-store",redirect:"error",signal:AbortSignal.timeout(6000)});
 if(!response.ok)return null;
 const p=parseIdentityProfile(await response.json());
 if(!p||p.principalId!==id||p.provisioningStatus!=="ACTIVE"||p.principalType!==(staff?"EMPLOYEE":"CUSTOMER")||!p.permissionGrants?.some(g=>g.permissionCode===code&&g.scopeType==="WAREHOUSE"&&g.scopeId===scope))return null;
 return {id,role,staff};
 }catch{return null}
}

type Line={id:string;name:string;sku:string;qty:number;price:number;requested:number;approved:number};
export type Ticket={orders:{code:string;requested:boolean;expires:string}[];code:string;caseCode:string;next:string;title:string;phase:number;handler:string;role:string;note:string;question:string;messages:string[];decision:string;result:string;total:number;exchange:boolean;tracking:string;lines:Line[];actions:{id:string;label:string}[];stamp:string;key:string;otp:boolean};
export async function bridge(actor:Actor,code:string,form?:FormData){
 const data=new URLSearchParams();
 if(form)for(const [key,value] of form.entries()){
 if(typeof value==="string"&&(/^[a-f0-9-]{36}$/.test(key)||["stage","key","action","kind","reason","note","otp"].includes(key)))data.set(key,value)
 }
 const response=await fetch("http://pbl6-after-core:8006/native?order="+encodeURIComponent(code),{
 method:form?"POST":"GET",headers:{"X-QA-Principal":actor.id,"X-QA-Secret":process.env.AFTERSALES_QA_KEY!},
 body:form?data:undefined,cache:"no-store",redirect:"error",signal:AbortSignal.timeout(20000)});
 return response
}
