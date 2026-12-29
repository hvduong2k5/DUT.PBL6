import type { Metadata } from "next";
import { Suspense } from "react";
import { SiteFooter } from "@/components/layout/site-footer";
import { SiteHeader } from "@/components/layout/site-header";
import { GuestOrderLookup } from "./guest-order-lookup";

export const metadata: Metadata = { title: "Tra cứu đơn hàng", description: "Xác minh quyền sở hữu để tra cứu đơn hàng Gói Huế." };

export default function TrackOrderPage() {
  return <><SiteHeader /><Suspense fallback={null}><GuestOrderLookup /></Suspense><SiteFooter /></>;
}
