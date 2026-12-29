"use client";

import { useRef, useState } from "react";
import styles from "../care-returns/workspace.module.css";

type Unit = { case_id: string; case_number: string; sku: string; next: "PACK" | "DISPATCH" };
const endpoint = "/api/admin/return-replacements";
async function replacementError(result: Response) {
  const data = await result.json().catch(() => null) as { code?: string } | null;
  return Error(data?.code === "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED"
    ? "Chưa cấu hình kho xuất hàng thay thế trên hệ thống. Báo quản trị hệ thống đặt mã kho QA rồi thử lại."
    : result.status === 403 ? "Tài khoản chưa có quyền xuất hàng thay thế tại kho này." : "");
}

export function ReplacementDesk() {
  const [items, setItems] = useState<Unit[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const commands = useRef(new Map<string, string>());
  async function refresh(unit?: Unit) {
    if (busy) return;
    setBusy(true);
    setMessage("");
    try {
      if (unit) {
        const ref = unit.case_id + unit.next;
        const key = commands.current.get(ref) ?? crypto.randomUUID();
        commands.current.set(ref, key);
        const result = await fetch(endpoint, {
          method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": key },
          body: JSON.stringify({ case_id: unit.case_id, action: unit.next })
        });
        if (!result.ok) throw await replacementError(result);
      }
      const result = await fetch(endpoint, { cache: "no-store" });
      if (!result.ok) throw await replacementError(result);
      const data = await result.json();
      setItems(data.items);
      setMessage(unit ? unit.next === "PACK" ? "Đã đóng gói một sản phẩm thay thế." : "Đã bàn giao nội bộ. Chờ khách xác nhận." : data.items.length ? "" : "Không có hàng thay thế chờ xử lý.");
    } catch (error) {
      setItems([]);
      setMessage(error instanceof Error && error.message ? error.message : "Chưa xác nhận được trạng thái. Tải lại danh sách để đối chiếu trước khi tiếp tục.");
    } finally { setBusy(false); }
  }
  return <section className={styles.workspace} aria-label="Xuất hàng thay thế QA">
    <h1>Xuất hàng thay thế</h1>
    <p>Chỉ dùng tồn QA đã cấp riêng. Hàng trả vẫn cách ly. Bàn giao nội bộ không đặt vận đơn.</p>
    <div className={styles.toolbar}><button type="button" className="admin-primary-button" disabled={busy} onClick={() => void refresh()}>{busy ? "Đang tải danh sách…" : "Tải danh sách xuất đổi"}</button></div>
    {message && <p role="status">{message}</p>}
    {items.map(unit => <article key={unit.case_id}>
      <h2>{unit.case_number}</h2><p>{unit.sku} · 1 sản phẩm</p>
      <button type="button" className="admin-secondary-button" disabled={busy} onClick={() => void refresh(unit)}>{unit.next === "PACK" ? "Đóng gói hàng thay thế" : "Xác nhận bàn giao nội bộ"}</button>
    </article>)}
  </section>;
}
