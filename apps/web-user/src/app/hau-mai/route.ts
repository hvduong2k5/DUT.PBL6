import { NextRequest,NextResponse } from "next/server";
export function GET(request:NextRequest){
 if(!process.env.AFTERSALES_QA_KEY)return new Response(null,{status:404});
 const choice=request.nextUrl.searchParams.get("view");
 const entry=choice==="staff"?"/admin/care/returns":"/account/orders";
 const response=NextResponse.redirect(new URL(choice==="exit"?"/":"/api/auth/oidc/login?returnUrl="+encodeURIComponent(entry),process.env.WEB_PUBLIC_URL),303);
 response.headers.set("Cache-Control","private, no-store");
 response.cookies.set("pbl_after_demo","1",{secure:true,httpOnly:true,sameSite:"lax",path:"/",maxAge:choice==="exit"?0:7200});
 return response;
}
