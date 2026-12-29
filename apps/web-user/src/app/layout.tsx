import type { Metadata } from "next";
import { AuthProvider } from "@/components/auth/auth-provider";
import { RecommendationProvider } from "@/components/recommendation/recommendation-provider";
import "@fontsource-variable/playfair-display";
import "@fontsource/be-vietnam-pro/400.css";
import "@fontsource/be-vietnam-pro/500.css";
import "@fontsource/be-vietnam-pro/600.css";
import "@fontsource/be-vietnam-pro/700.css";
import "./globals.css";
import "@/styles/scrollbar.css";
import "@/styles/heritage.css";
import "@/styles/heritage-shell.css";
import "@/styles/heritage-home.css";
import "@/styles/heritage-pages.css";
import "@/styles/heritage-features.css";

export const metadata: Metadata = {
  title: { default: "Gói Huế", template: "%s · Gói Huế" },
  icons: { icon: { url: "/images/heritage/logo-goi-hue.svg", type: "image/svg+xml", sizes: "any" } },
  description: "Tinh hoa bánh mứt Cố Đô và trải nghiệm thành viên Tri Kỷ."
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="vi" data-scroll-behavior="smooth"><body><AuthProvider><RecommendationProvider>{children}</RecommendationProvider></AuthProvider></body></html>;
}
