"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import type { OrderDetail } from "@/lib/orders/types";
import { useAuth } from "@/components/auth/auth-provider";
import { clearPendingCheckout } from "@/lib/checkout/pending-checkout";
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
    catch (cause) { setError(cause instanceof PublicApiError ? cause.message : "Không thể mở xác nhận Order."); }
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

  return <main className="order-confirmation-page">
    <ol className="payment-steps" aria-label="Tiến trình mua hàng"><li className="done"><span>✓</span><div><strong>Giỏ hàng</strong><small>Hoàn tất</small></div></li><li className="done"><span>✓</span><div><strong>Checkout &amp; Payment</strong><small>Đã tạo Order</small></div></li><li className="active"><span>3</span><div><strong>Xác nhận &amp; tracking</strong><small>Đang hoạt động</small></div></li></ol>
    <section className="order-confirmation-hero"><span className="order-confirmation-seal">✓</span><p className="eyebrow">Order đã được tiếp nhận</p><h1>{order.status === "PENDING_PAYMENT" ? "Order đang chờ thanh toán" : "Đặt hàng thành công — cảm ơn bạn"}</h1><p>{order.statusDescription} Bạn có thể theo dõi các mốc công khai mà không cần dựa vào dữ liệu Catalog hiện tại.</p><div><small>Mã Order</small><strong>#{order.orderNumber}</strong><button type="button" onClick={() => void navigator.clipboard.writeText(order.orderNumber)}>Sao chép mã</button></div></section>
    <section className="order-status-grid confirmation"><article><span className="gh-emblem" aria-hidden="true" /><div><small>Order</small><strong>{order.statusLabel}</strong><p>{order.statusDescription}</p></div></article><article><span className="gh-emblem" aria-hidden="true" /><div><small>Payment</small><strong>{order.payment.label}</strong><p>{order.payment.method} · chỉ nguồn tin cậy mới xác minh Payment.</p></div></article><article><span className="gh-emblem" aria-hidden="true" /><div><small>Inventory</small><strong>{order.stock.label}</strong><p>{order.stock.status}</p></div></article></section>
    <div className="order-confirmation-layout"><section className="order-confirmation-card"><header><div><p className="eyebrow">Snapshot đã chốt</p><h2>Thức quà trong Order</h2></div><b>{order.lines.reduce((total, line) => total + line.quantity, 0)} sản phẩm</b></header><div>{order.lines.map((line) => <article key={line.lineId}><span className="gh-emblem" aria-hidden="true" /><div><strong>{line.productName}</strong><small>{line.skuLabel} • Số lượng {line.quantity}</small></div><b>{line.lineSubtotalVnd === undefined ? "Chưa có giá dòng" : VND.format(line.lineSubtotalVnd)}</b></article>)}</div><dl><div><dt>Tạm tính</dt><dd>{VND.format(order.pricing.subtotalVnd)}</dd></div><div><dt>Phí vận chuyển</dt><dd>{VND.format(order.pricing.shippingFeeVnd)}</dd></div>{order.pricing.discountVnd ? <div><dt>Ưu đãi</dt><dd>−{VND.format(order.pricing.discountVnd)}</dd></div> : null}<div><dt>Tổng thanh toán</dt><dd>{VND.format(order.pricing.totalVnd)}</dd></div></dl></section><aside className="order-confirmation-card recipient"><p className="eyebrow">Thông tin nhận hàng</p>{order.recipient ? <><h2>{order.recipient.fullName}</h2><dl><div><dt>Liên hệ</dt><dd>{order.recipient.phoneDisplay}</dd></div><div><dt>Địa chỉ</dt><dd>{order.recipient.addressDisplay}</dd></div><div><dt>Phương thức</dt><dd>{order.payment.method}</dd></div></dl></> : <p>Order response chưa chứa immutable snapshot địa chỉ.</p>}<div className="order-confirmation-note">Thông tin chỉ được đọc từ Order public contract và không sửa trực tiếp tại đây.</div></aside></div>
    <section className="order-confirmation-actions"><Link className="primary-link" href={`/orders/${encodeURIComponent(order.orderId)}`}>Theo dõi chi tiết Order</Link>{hasCapability("ORDER_HISTORY_VIEW") ? <Link className="secondary-link" href="/account/orders">Mở lịch sử Order</Link> : <Link className="secondary-link" href="/login?returnUrl=/account/orders">Đăng nhập để xem Order</Link>}<Link href="/products">Tiếp tục khám phá</Link></section>
  </main>;
}
