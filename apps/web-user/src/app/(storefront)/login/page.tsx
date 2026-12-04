import type { Metadata } from "next";
import Link from "next/link";
import { redirect } from "next/navigation";
import { AuthPage } from "@/components/layout/auth-page";
import { getSafeReturnUrl, isStaffReturnUrl } from "@/lib/auth/return-url";
import { LoginForm } from "./login-form";
import { usesOidc, usesIdentityBff } from "@/lib/auth/oidc-config";

export const metadata: Metadata = { title: "Đăng nhập tài khoản Tri Kỷ" };

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ returnUrl?: string | string[]; error?: string | string[] }> }) {
  const params = await searchParams;
  const returnUrl = getSafeReturnUrl(params.returnUrl);
  const externalLogin = usesOidc() || usesIdentityBff();
  const returnQuery = `?returnUrl=${encodeURIComponent(returnUrl)}`;
  const loginHref = `/api/auth/oidc/login${returnQuery}`;
  if (externalLogin && !params.error && process.env.WEB_DIRECT_KEYCLOAK_LOGIN_ENABLED === "true") {
    redirect(loginHref);
  }
  return (
    <AuthPage eyebrow="Cổng thành viên Hoàng Gia" title="Đăng Nhập Tài Khoản Tri Kỷ" description="Đăng nhập để tiếp tục thưởng lãm và đặt quà biếu." asideTitle="Tri Kỷ Hội Cung" asideBody="Trân trọng kính mời Quý Tri Kỷ mở lại lối xưa, thưởng thức những mẻ bánh truyền thống được tinh chế theo bí truyền ngự trù." benefits={[{ icon: "◇", title: "Tích Điểm Di Sản Kim Bảo", body: "Nhận điểm phong vị theo từng tráp bánh." }, { icon: "♨", title: "Mẻ Bánh Mới Vừa Ra Lò", body: "Đặc quyền đặt trước những thức quà mùa vụ." }, { icon: "♙", title: "Mừng Sinh Nhật Ngự Phẩm", body: "Trao tặng hộp quà hoàng triều độc bản." }]}>
      {externalLogin ? <div className="auth-form">
        <a className="primary-button" href={loginHref}>Tiếp tục đăng nhập</a>
        {!isStaffReturnUrl(returnUrl) && <p className="switch-flow">Chưa có tài khoản Tri Kỷ? <Link href={`/register${returnQuery}`}>Đăng ký ngay</Link></p>}
      </div> : <LoginForm returnUrl={returnUrl} />}
    </AuthPage>
  );
}
