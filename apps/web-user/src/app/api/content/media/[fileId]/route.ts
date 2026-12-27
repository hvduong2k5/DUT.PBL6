import { NextRequest, NextResponse } from "next/server";
import { gatewayUpstreamUrl } from "@/lib/upstream";

export const dynamic = "force-dynamic";
const UUID = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/iu;

export async function GET(_request: NextRequest, context: { params: Promise<{ fileId: string }> }) {
  const { fileId } = await context.params;
  if (!UUID.test(fileId)) {
    return NextResponse.json({ code: "INVALID_MEDIA_ID", message: "Mã tệp không hợp lệ." }, { status: 400 });
  }
  try {
    const upstream = await fetch(`${gatewayUpstreamUrl()}/media/${encodeURIComponent(fileId)}/view-url?expirySeconds=900`, {
      headers: { Accept: "application/json" },
      cache: "no-store",
      redirect: "manual",
    });
    const payload = await upstream.json().catch(() => ({} as Record<string, unknown>)) as Record<string, unknown>;
    if (!upstream.ok) {
      return NextResponse.json({
        code: typeof payload.code === "string" ? payload.code : "MEDIA_UNAVAILABLE",
        message: typeof payload.message === "string" ? payload.message : "Không thể tải ảnh.",
      }, { status: upstream.status });
    }
    const url = typeof payload.url === "string" ? payload.url : "";
    if (!url || !/^https?:\/\//i.test(url)) {
      return NextResponse.json({ code: "MEDIA_RESPONSE_INVALID", message: "Liên kết ảnh không hợp lệ." }, { status: 502 });
    }
    return NextResponse.redirect(url, { status: 302 });
  } catch {
    return NextResponse.json({ code: "MEDIA_UPSTREAM_UNAVAILABLE", message: "Không thể kết nối dịch vụ Media." }, { status: 503 });
  }
}
