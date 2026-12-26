"use client";

import { SearchIcon } from "@/components/layout/icons";
import { useCallback, useEffect, useMemo, useState } from "react";
import type { AdminOrderDetail, AdminOrderList, AdminOrderSlaState, AdminOrderStatus, AdminOrderSummary, AdminPaymentStatus } from "@/features/employee/orders/types";
import { AdminOrderApiError } from "@/features/employee/orders/types";
import { adminOrderService } from "@/features/employee/orders/service";
import { orderListFromItems } from "./live";

const DATE_TIME = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });
const MONEY = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });

function Status({ code, label, prefix = "order" }: { code: string; label: string; prefix?: string }) { return <span className={`admin-status ${prefix}-${code.toLowerCase()}`}>{label}</span>; }
function Modal({ title, subtitle, onClose, children }: { title: string; subtitle?: string; onClose: () => void; children: React.ReactNode }) { return <div className="admin-modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}><section className="admin-modal wide" role="dialog" aria-modal="true" aria-label={title}><header><div><h2>{title}</h2>{subtitle ? <p>{subtitle}</p> : null}</div><button type="button" onClick={onClose} aria-label="Đóng popup">×</button></header>{children}</section></div>; }

export function OrderWorkspace() {
  const [data, setData] = useState<AdminOrderList | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState("");
  const [status, setStatus] = useState<"ALL" | AdminOrderStatus>("ALL");
  const [query, setQuery] = useState("");
  const [source, setSource] = useState("ALL");
  const [payment, setPayment] = useState<"ALL" | AdminPaymentStatus>("ALL");
  const [sla, setSla] = useState<"ALL" | AdminOrderSlaState>("ALL");
  const [menuId, setMenuId] = useState("");
  const [selected, setSelected] = useState<AdminOrderSummary | null>(null);
  const [detail, setDetail] = useState<AdminOrderDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState("");
  const [loadingMore, setLoadingMore] = useState(false);
  const [queue, setQueue] = useState(false);
  const load = useCallback(async () => {
    setLoading(true);
    setLoadError("");
    try {
      setData(await adminOrderService.list(undefined, queue));
    } catch (cause) {
      setData(null);
      setLoadError(cause instanceof AdminOrderApiError ? cause.message : "Không thể tải hàng đợi đơn hàng.");
    } finally {
      setLoading(false);
    }
  }, [queue]);
  useEffect(() => { void Promise.resolve().then(load); }, [load]);
  const filtered = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase("vi");
    return data?.items.filter((item) => (status === "ALL" || item.status === status) && (source === "ALL" || item.source === source) && (payment === "ALL" || item.paymentStatus === payment) && (sla === "ALL" || item.slaState === sla) && (!needle || [item.orderNumber, item.customerLabel, item.fulfillmentStageLabel].some((value) => value.toLocaleLowerCase("vi").includes(needle)))) ?? [];
  }, [data, payment, query, sla, source, status]);
  const overdue = data?.items.filter((item) => item.slaState === "OVERDUE").length ?? 0;
  const atRisk = data?.items.filter((item) => item.slaState === "AT_RISK").length ?? 0;
  const blocked = data?.items.filter((item) => item.blockedReason).length ?? 0;
  async function openDetail(item: AdminOrderSummary) {
    setMenuId(""); setSelected(item); setDetail(null); setDetailError(""); setDetailLoading(true);
    try {
      const result = await adminOrderService.detail(item.orderId);
      setDetail(data?.nextCursor === undefined ? { ...result, ...item } : result);
    }
    catch (cause) { setDetailError(cause instanceof AdminOrderApiError ? `${cause.message}${cause.code && cause.code !== "UNKNOWN_ERROR" ? ` (mã: ${cause.code}${cause.status ? `, ${cause.status}` : ""})` : cause.status ? ` (${cause.status})` : ""}` : "Không thể tải chi tiết đơn hàng."); }
    finally { setDetailLoading(false); }
  }
  async function loadMore() {
    if (!data?.nextCursor || loadingMore) return;
    setLoadingMore(true);
    setLoadError("");
    try {
      const next = await adminOrderService.list(data.nextCursor, queue);
      const items = new Map(data.items.map((item) => [item.orderId, item]));
      for (const item of next.items) items.set(item.orderId, item);
      setData(orderListFromItems(Array.from(items.values()), next.calculatedAt, next.nextCursor ?? null));
    } catch (cause) {
      setLoadError(cause instanceof AdminOrderApiError ? cause.message : "Không thể tải thêm đơn hàng.");
    } finally {
      setLoadingMore(false);
    }
  }
  if (loading) return <div className="admin-page"><div className="admin-page-skeleton"><div /><div /><div /></div></div>;
  if (!data) return <div className="admin-page"><section className="admin-error-state"><span>!</span><h1>Chưa thể tải đơn hàng</h1><p>{loadError}</p><button className="admin-primary-button" onClick={() => void load()}>Thử lại</button></section></div>;
  return <div className="admin-page"><header className="admin-page-header"><div><nav>Quản trị <span>›</span> Kinh doanh <span>›</span> Đơn hàng</nav><h1>Quản lý đơn hàng</h1><p>Theo dõi hàng đợi xử lý, thời hạn xử lý (SLA) và trạng thái từng phần của đơn hàng.</p></div><div className="admin-page-actions">{data.nextCursor !== undefined ? <button className="admin-secondary-button" type="button" disabled={loadingMore} aria-pressed={queue} onClick={() => { setStatus("ALL"); setQueue(!queue); }}>{queue ? "Xem tất cả đơn" : "Hàng đợi cần xử lý"}</button> : null}<button className="admin-secondary-button" type="button" disabled={loadingMore} onClick={() => void load()}>Làm mới</button></div></header>
    <section className="admin-summary-grid"><article><span>Đơn đã tải</span><strong>{data.items.length}</strong><small>Theo phạm vi truy cập được cấp</small></article><article><span>{data.nextCursor === undefined ? "Sắp quá hạn xử lý" : "Có mốc hạn xử lý"}</span><strong>{data.nextCursor === undefined ? atRisk : data.items.filter((item) => item.slaDueAt).length}</strong><small>Trong số đơn đã tải</small></article><article><span>Quá hạn xử lý</span><strong>{overdue}</strong><small>Cần xác định công đoạn chịu trách nhiệm</small></article><article><span>Đang bị chặn</span><strong>{blocked}</strong><small>Lý do chặn hiển thị trong chi tiết</small></article></section>
    <section className="admin-list-card"><div className="admin-status-tabs" role="tablist" aria-label="Lọc trạng thái đơn hàng">{data.statusCounts.map((item) => <button className={status === item.status ? "active" : ""} type="button" role="tab" aria-selected={status === item.status} onClick={() => setStatus(item.status)} key={item.status}>{item.label}<b>{item.count}</b></button>)}</div><div className="admin-list-toolbar order-toolbar"><label className="admin-table-search"><span aria-hidden="true"><SearchIcon /></span><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Tìm mã đơn, khách hàng hoặc công đoạn…" /></label><label><span className="sr-only">Nguồn đơn</span><select value={source} onChange={(event) => setSource(event.target.value)}><option value="ALL">Mọi nguồn đơn</option>{data.sources.map((item) => <option value={item.source} key={item.source}>{item.label}</option>)}</select></label><label><span className="sr-only">Thanh toán</span><select value={payment} onChange={(event) => setPayment(event.target.value as "ALL" | AdminPaymentStatus)}><option value="ALL">Mọi thanh toán</option>{data.paymentStatuses.map((item) => <option value={item.status} key={item.status}>{item.label}</option>)}</select></label><label><span className="sr-only">Hạn xử lý</span><select value={sla} onChange={(event) => setSla(event.target.value as "ALL" | AdminOrderSlaState)}><option value="ALL">Mọi trạng thái hạn xử lý (SLA)</option><option value="ON_TRACK">Trong hạn xử lý</option><option value="AT_RISK">Sắp quá hạn xử lý</option><option value="OVERDUE">Quá hạn xử lý</option><option value="COMPLETE">Đã kết thúc</option><option value="UNAVAILABLE">Chưa có mốc hạn</option></select></label><button className="admin-filter-reset" type="button" onClick={() => { setQuery(""); setSource("ALL"); setPayment("ALL"); setSla("ALL"); setStatus("ALL"); }}>Đặt lại</button></div><div className="admin-table-meta"><span>Hiển thị <strong>{filtered.length}</strong> đơn hàng</span><span>Cập nhật lúc {DATE_TIME.format(new Date(data.calculatedAt))}</span></div>
      <div className="admin-table-wrap"><table className="admin-table admin-order-table"><thead><tr><th>Đơn hàng</th><th>Khách hàng</th><th>Nguồn</th><th>Trạng thái đơn</th><th>Thanh toán</th><th>Giá trị</th><th>Công đoạn / Hạn xử lý (SLA)</th><th>Cập nhật</th><th aria-label="Tùy chọn" /></tr></thead><tbody>{filtered.map((item) => <tr key={item.orderId}><td><strong>{item.orderNumber}</strong><small>{DATE_TIME.format(new Date(item.placedAt))} · {item.itemCount} sản phẩm</small></td><td><strong>{item.customerLabel}</strong></td><td>{item.sourceLabel}</td><td><Status code={item.status} label={item.statusLabel} /></td><td><Status code={item.paymentStatus} label={item.paymentStatusLabel} prefix="payment" /></td><td><strong>{MONEY.format(item.totalVnd)}</strong></td><td><strong>{item.fulfillmentStageLabel}</strong><small><Status code={item.slaState} label={item.slaLabel} prefix="sla" />{item.blockedReason ? <em className="order-blocked">Bị chặn</em> : null}</small></td><td>{DATE_TIME.format(new Date(item.updatedAt))}</td><td className="admin-action-cell"><button type="button" aria-label={`Tùy chọn ${item.orderNumber}`} onClick={() => setMenuId((current) => current === item.orderId ? "" : item.orderId)}>•••</button>{menuId === item.orderId ? <div className="admin-row-menu"><button type="button" onClick={() => void openDetail(item)}>Xem chi tiết</button></div> : null}</td></tr>)}</tbody></table>{!filtered.length ? <div className="admin-empty"><h3>Không có đơn hàng phù hợp</h3><p>Hãy thay đổi trạng thái, từ khóa hoặc bộ lọc hiện tại.</p></div> : null}</div><footer className="admin-pagination"><span>{data.items.length} đơn đã tải</span>{data.nextCursor ? <button className="admin-secondary-button" type="button" disabled={loadingMore} onClick={() => void loadMore()}>{loadingMore ? "Đang tải…" : "Tải thêm"}</button> : null}</footer>{loadError ? <p role="alert" className="admin-inline-error">{loadError}</p> : null}</section>
    {selected ? <Modal title={`Đơn hàng · ${selected.orderNumber}`} subtitle={selected.sourceLabel} onClose={() => setSelected(null)}>{detailLoading ? <div className="admin-modal-loading">Đang tải snapshot và trạng thái liên quan…</div> : detail ? <OrderDetailContent detail={detail} /> : <div className="admin-inline-error">{detailError}</div>}</Modal> : null}
  </div>;
}

function RelatedStateCard({ title, value, methodLabel }: { title: string; value: AdminOrderDetail["reservation"]; methodLabel?: string }) {
  return <article><span>{title}</span><strong>{value.label}</strong>{methodLabel ? <small>Phương thức: {methodLabel}</small> : null}{value.reference ? <small>{value.reference}</small> : null}{value.note ? <p>{value.note}</p> : null}</article>;
}

function OrderDetailContent({ detail }: { detail: AdminOrderDetail }) {
  return <div className="admin-order-detail"><div className="admin-detail-summary"><Status code={detail.status} label={detail.statusLabel} /><Status code={detail.paymentStatus} label={detail.paymentStatusLabel} prefix="payment" /><Status code={detail.slaState} label={detail.slaLabel} prefix="sla" /><span>{detail.fulfillmentStageLabel}</span></div>{detail.blockedReason ? <section className="admin-order-blocker"><strong>Đơn đang bị chặn</strong><p>{detail.blockedReason}</p></section> : null}<div className="admin-detail-grid"><section><h3>Thông tin đơn hàng</h3><dl><div><dt>Nguồn</dt><dd>{detail.sourceLabel}</dd></div><div><dt>Thời điểm đặt</dt><dd>{DATE_TIME.format(new Date(detail.placedAt))}</dd></div><div><dt>Số sản phẩm</dt><dd>{detail.itemCount}</dd></div><div><dt>Hạn xử lý (SLA)</dt><dd>{detail.slaDueAt ? DATE_TIME.format(new Date(detail.slaDueAt)) : "Không áp dụng"}</dd></div></dl></section><section><h3>Người nhận {detail.recipient.masked ? <small>· dữ liệu đã ẩn theo quyền</small> : null}</h3><dl><div><dt>Họ tên</dt><dd>{detail.recipient.displayName}</dd></div><div><dt>Điện thoại</dt><dd>{detail.recipient.phoneDisplay}</dd></div><div><dt>Email</dt><dd>{detail.recipient.emailDisplay}</dd></div><div><dt>Địa chỉ</dt><dd>{detail.recipient.addressDisplay}</dd></div>{detail.recipient.deliveryNote ? <div><dt>Ghi chú</dt><dd>{detail.recipient.deliveryNote}</dd></div> : null}</dl></section></div><section><header className="admin-section-heading"><div><h3>Trạng thái các phần liên quan</h3><p>Hiển thị riêng từng phần; không suy trạng thái thanh toán, tồn kho hay vận chuyển từ trạng thái đơn hàng.</p></div></header><div className="admin-order-state-grid"><RelatedStateCard title="Thanh toán" value={detail.payment} methodLabel={detail.payment.methodLabel} /><RelatedStateCard title="Giữ tồn kho" value={detail.reservation} /><RelatedStateCard title="Đóng gói" value={detail.packing} /><RelatedStateCard title="Vận chuyển" value={detail.shipping} /></div></section><section><header className="admin-section-heading"><div><h3>Thông tin sản phẩm lúc đặt</h3><p>Tên sản phẩm, mã biến thể (SKU) và đơn giá được lưu tại thời điểm đặt; không lấy lại từ danh mục hiện tại.</p></div></header><div className="admin-table-wrap"><table className="admin-permission-table admin-order-line-table"><thead><tr><th>Sản phẩm</th><th>Mã biến thể (SKU)</th><th>Số lượng</th><th>Đơn giá</th><th>Thành tiền</th></tr></thead><tbody>{detail.lines.map((line) => <tr key={line.lineId}><td><strong>{line.productName}</strong></td><td><strong>{line.skuCode}</strong><small>{line.skuLabel}</small></td><td>{line.quantity}</td><td>{MONEY.format(line.unitPriceVnd)}</td><td><strong>{MONEY.format(line.lineSubtotalVnd)}</strong></td></tr>)}</tbody></table></div><div className="admin-order-pricing"><span>Tạm tính <b>{MONEY.format(detail.pricing.subtotalVnd)}</b></span><span>Phí vận chuyển <b>{MONEY.format(detail.pricing.shippingFeeVnd)}</b></span><span>Giảm giá <b>-{MONEY.format(detail.pricing.discountVnd)}</b></span><strong>Tổng cộng <b>{MONEY.format(detail.pricing.totalVnd)}</b></strong></div></section><section><header className="admin-section-heading"><div><h3>Lịch sử trạng thái đơn</h3><p>Lịch sử trạng thái đơn không thay thế nhật ký kiểm toán của các hệ thống thanh toán, kho, đóng gói và vận chuyển.</p></div></header><ol className="admin-order-timeline">{detail.timeline.map((event) => <li key={event.eventId}><span /><div><strong>{event.toStatusLabel}</strong><small>{DATE_TIME.format(new Date(event.occurredAt))}{event.actorLabel ? ` · ${event.actorLabel}` : ""}{event.sourceLabel ? ` · ${event.sourceLabel}` : ""}</small>{event.reason ? <p>{event.reason}</p> : null}</div></li>)}</ol></section><footer>Chưa có thao tác đổi trạng thái, hủy đơn hoặc hoàn tiền. Các thao tác này chỉ mở khi quy tắc chuyển trạng thái, thời hạn xử lý, quyền người thực hiện và chính sách hủy được chốt.</footer></div>;
}
