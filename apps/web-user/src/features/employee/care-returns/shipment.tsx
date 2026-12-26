"use client";

import { useEffect, useRef, useState } from "react";
import { caseIdPattern } from "./model";
import { parseShipmentStatus, shipmentStatusLabels, type ReturnShipmentStatus } from "./shipment-model";

export function ShipmentSnapshot({ value }: { value: ReturnShipmentStatus }) {
  return <dl><dt>Trạng thái tạo chuyến</dt><dd>{shipmentStatusLabels[value.status]}</dd><dt>Mã chuyến</dt><dd>{value.return_shipment_id}</dd><dt>Phiên bản Shipping</dt><dd>{value.revision}</dd></dl>;
}

export function ReturnShipment({ caseId, shipmentId }: { caseId: string; shipmentId: string }) {
  const [value, setValue] = useState<ReturnShipmentStatus>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [retryUntil, setRetryUntil] = useState(0);
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => { pending.current?.abort(); pending.current = null; }, []);
  useEffect(() => {
    if (!retryUntil) return;
    const timer = setTimeout(() => setRetryUntil(0), Math.max(0, retryUntil - Date.now()));
    return () => clearTimeout(timer);
  }, [retryUntil]);
  async function load() {
    if (pending.current || retryUntil > Date.now()) return;
    if (!caseIdPattern.test(caseId) || !caseIdPattern.test(shipmentId)) { setError("Mã hồ sơ hoặc chuyến không hợp lệ. Tải lại chi tiết."); return; }
    const controller = new AbortController(); pending.current = controller;
    const timer = setTimeout(() => controller.abort(), 15000);
    setBusy(true); setError(""); setValue(undefined);
    try {
      const response = await fetch(`/api/admin/care-returns/cases/${caseId}/reverse-shipment`, { cache: "no-store", signal: controller.signal });
      if (controller.signal.aborted || pending.current !== controller) return;
      if (!response.ok) {
        const retry = response.headers.get("retry-after");
        if (response.status === 429) setRetryUntil(Date.now() + (/^[0-9]{1,6}$/u.test(retry ?? "") ? Math.max(1, Number(retry)) : 5) * 1000);
        throw new Error(response.status === 401 ? "Phiên đã hết hạn. Đăng nhập lại bằng tài khoản nhân viên." : response.status === 403 ? "Không đủ quyền hoặc phạm vi xem chuyến hoàn." : response.status === 404 ? "Hồ sơ không tồn tại hoặc tính năng chưa bật. Tải lại chi tiết." : response.status === 429 ? "Đang giới hạn yêu cầu. Chờ trước khi thử lại." : "Chưa đọc được trạng thái Shipping. Không tạo lại chuyến; hãy thử lại sau.");
      }
      const result = parseShipmentStatus(await response.json(), shipmentId);
      if (!controller.signal.aborted && result) setValue(result);
    } catch (cause) {
      if (pending.current === controller) setError(controller.signal.aborted ? "Yêu cầu đã hết thời gian. Chưa xác nhận được trạng thái chuyến." : cause instanceof Error ? cause.message : "Chưa đọc được trạng thái chuyến hoàn.");
    } finally {
      clearTimeout(timer);
      if (pending.current === controller) { pending.current = null; setBusy(false); }
    }
  }
  return <section className="wr-snapshot" aria-label="Trạng thái chuyến hoàn">
    <h3>Chuyến lấy hàng hoàn</h3>
    <p>Chỉ theo dõi bước tạo chuyến; không xác nhận đã lấy hàng, nhận kho, nhập tồn hoặc hoàn tiền.</p>
    {!shipmentId ? <p>Chưa có mã chuyến liên kết trong hồ sơ.</p> : <>
      <p>Mã liên kết: {shipmentId}</p>
      <button type="button" className="admin-secondary-button" disabled={busy || retryUntil !== 0} onClick={() => void load()}>{busy ? "Đang tải trạng thái…" : retryUntil ? "Chờ trước khi tải lại" : "Tải trạng thái chuyến hoàn"}</button>
      {busy && <p role="status">Đang đọc Shipping…</p>}
      {value && <ShipmentSnapshot value={value} />}
    </>}
    {error && <p className="wr-message" role="alert">{error}</p>}
  </section>;
}
