"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import type { OrderDetail } from "@/lib/orders/types";
import { confirmationStatus, orderVariant } from "@/lib/orders/display";
import { useAuth } from "@/components/auth/auth-provider";
import { clearPendingCheckout } from "@/lib/checkout/pending-checkout";
import { MVP_FEATURE_GATES } from "@/lib/mvp-feature-gates";
import { recordGuestOrder } from "@/lib/orders/guest-orders";
import { PublicApiError } from "@/lib/api-contract";
import { orderService } from "@/services/order-service";
import { useCustomerSession } from "@/components/auth/customer-session-provider";

const VND = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });

export function OrderConfirmationFlow({ orderId }: { orderId: string }) {
  const { status: authStatus } = useAuth();
  const { hasCapability } = useCustomerSession();
  const searchParams = useSearchParams();
  const scenario = searchParams.get("mockScenario") ?? undefined;
  const [order, setOrder] = useState<OrderDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true); setError("");
    try {
      const confirmed = await orderService.detail(orderId, scenario);
      clearPendingCheckout({ orderId: confirmed.orderId });
      setOrder(confirmed);
    }
    catch (cause) { setError(cause instanceof PublicApiError ? cause.message : "Không thể mở xác nhận đơn hàng."); }
    finally { setLoading(false); }
  }, [orderId, scenario]);

  useEffect(() => { void Promise.resolve().then(load); }, [load]);

  useEffect(() => {
    if (authStatus === "guest" && order) {
      recordGuestOrder({ orderId: order.orderId, orderCode: order.orderNumber, totalVnd: order.pricing.totalVnd, placedAt: order.placedAt });
    }
  }, [authStatus, order]);

  if (loading) return <main className="order-confirmation-page"><div className="order-confirmation-loading" aria-busy="true" /></main>;
  if (!order) return <main className="order-confirmation-page"><section className="orders-state error"><span>!</span><h1>Chưa thể mở xác nhận</h1><p>{error}</p><button className="secondary-button" onClick={() => void load()}>Thử lại</button></section></main>;

  const { title, symbol } = confirmationStatus(order);

  return <main className="order-confirmation-page">
    <section className="order-confirmation-hero">
      <span className="order-confirmation-seal" aria-hidden="true">{symbol}</span>
      <h1>{title}</h1>
      {order.operationalHold || order.hasActiveCase ? <p>{order.statusDescription}</p> : null}
    </section>
    <section className="order-status-grid confirmation">
      <article><span className="gh-emblem" aria-hidden="true" /><div><small>Đơn hàng</small><strong>{order.statusLabel}</strong></div></article>
      <article><span className="gh-emblem" aria-hidden="true" /><div><small>Thanh toán</small><strong>{order.payment.label}</strong></div></article>
      <article><span className="gh-emblem" aria-hidden="true" /><div><small>Chuẩn bị hàng</small><strong>{order.stock.label}</strong></div></article>
    </section>
    <div className="order-confirmation-layout">
      <section className="order-confirmation-card">
        <header><h2>Sản phẩm đã đặt</h2><b>{order.lines.reduce((total, line) => total + line.quantity, 0)} sản phẩm</b></header>
        <div>{order.lines.map((line) => <article key={line.lineId}>
          <span className="gh-emblem" aria-hidden="true" />
          <div><strong>{line.productName}</strong><small>{[orderVariant(line, order.lines), `Số lượng ${line.quantity}`].filter(Boolean).join(" · ")}</small></div>
          <b>{line.lineSubtotalVnd === undefined ? "Chưa có giá" : VND.format(line.lineSubtotalVnd)}</b>
        </article>)}</div>
        <dl>
          <div><dt>Tạm tính</dt><dd>{VND.format(order.pricing.subtotalVnd)}</dd></div>
          <div><dt>Phí vận chuyển</dt><dd>{VND.format(order.pricing.shippingFeeVnd)}</dd></div>
          {order.pricing.discountVnd ? <div><dt>Ưu đãi</dt><dd>−{VND.format(order.pricing.discountVnd)}</dd></div> : null}
          <div><dt>Tổng thanh toán</dt><dd>{VND.format(order.pricing.totalVnd)}</dd></div>
        </dl>
      </section>
      <aside className="order-confirmation-card recipient">
        <p className="eyebrow">Thông tin nhận hàng</p>
        {order.recipient ? <>
          <h2>{order.recipient.fullName}</h2>
          <dl>
            <div><dt>Liên hệ</dt><dd>{order.recipient.phoneDisplay}</dd></div>
            <div><dt>Địa chỉ</dt><dd>{order.recipient.addressDisplay}</dd></div>
            <div><dt>Phương thức</dt><dd>{order.payment.method === "COD" ? "Thanh toán khi nhận hàng" : order.payment.method === "VIETQR" ? "Chuyển khoản VietQR" : order.payment.method}</dd></div>
          </dl>
        </> : <p>Chưa có thông tin nhận hàng.</p>}
      </aside>
    </div>
    <section className="order-confirmation-actions">
      <Link className="primary-link" href={`/orders/${encodeURIComponent(order.orderId)}`}>Xem chi tiết đơn hàng</Link>
      {hasCapability("ORDER_HISTORY_VIEW") ? <Link className="secondary-link" href="/account/orders">Lịch sử đơn hàng</Link> : MVP_FEATURE_GATES.guestOrder && authStatus === "guest" ? <Link className="secondary-link" href="/track-order">Tra cứu đơn hàng</Link> : null}
      <Link href="/products">Tiếp tục mua sắm</Link>
    </section>
  </main>;
}
