"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { hasGlobalPermission } from "@/features/employee/shared/permissions";
import { couponService } from "./service";
import {
  COUPON_DISCOUNT_LABELS, COUPON_STATUS_LABELS, CouponApiError,
  type AdminCoupon, type CouponDiscountType, type CouponInput
} from "./types";

const PAGE_SIZE = 25;

const money = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND", maximumFractionDigits: 0 });
const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

function discountLabel(coupon: AdminCoupon): string {
  if (coupon.discountType === "PERCENTAGE") {
    return coupon.maxDiscountAmount
      ? `Giảm ${coupon.discountValue}% (tối đa ${money.format(coupon.maxDiscountAmount)})`
      : `Giảm ${coupon.discountValue}%`;
  }
  if (coupon.discountType === "FIXED_AMOUNT") return `Giảm ${money.format(coupon.discountValue)}`;
  return "Miễn phí vận chuyển";
}

function toLocalInput(iso: string): string {
  const date = new Date(iso);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

interface CouponDraft {
  code: string;
  discountType: CouponDiscountType;
  discountValue: string;
  maxDiscountAmount: string;
  minimumOrderAmount: string;
  maxRedemptions: string;
  maxRedemptionsPerCustomer: string;
  startsAt: string;
  endsAt: string;
}

function emptyDraft(): CouponDraft {
  const now = new Date();
  const nextWeek = new Date(now.getTime() + 7 * 24 * 60 * 60 * 1000);
  return {
    code: "", discountType: "PERCENTAGE", discountValue: "10", maxDiscountAmount: "",
    minimumOrderAmount: "0", maxRedemptions: "", maxRedemptionsPerCustomer: "",
    startsAt: toLocalInput(now.toISOString()), endsAt: toLocalInput(nextWeek.toISOString())
  };
}

function draftFromCoupon(coupon: AdminCoupon): CouponDraft {
  return {
    code: coupon.code,
    discountType: coupon.discountType,
    discountValue: String(coupon.discountValue),
    maxDiscountAmount: coupon.maxDiscountAmount === null ? "" : String(coupon.maxDiscountAmount),
    minimumOrderAmount: String(coupon.minimumOrderAmount),
    maxRedemptions: coupon.maxRedemptions === null ? "" : String(coupon.maxRedemptions),
    maxRedemptionsPerCustomer: coupon.maxRedemptionsPerCustomer === null ? "" : String(coupon.maxRedemptionsPerCustomer),
    startsAt: toLocalInput(coupon.startsAt),
    endsAt: toLocalInput(coupon.endsAt)
  };
}

function optionalNumber(value: string): number | null {
  return value.trim() === "" ? null : Number(value);
}

function draftToInput(draft: CouponDraft): CouponInput {
  return {
    code: draft.code.trim().toLocaleUpperCase("en"),
    discountType: draft.discountType,
    discountValue: draft.discountType === "FREE_SHIPPING" ? 0 : Number(draft.discountValue),
    maxDiscountAmount: optionalNumber(draft.maxDiscountAmount),
    minimumOrderAmount: Number(draft.minimumOrderAmount || 0),
    maxRedemptions: optionalNumber(draft.maxRedemptions),
    maxRedemptionsPerCustomer: optionalNumber(draft.maxRedemptionsPerCustomer),
    startsAt: new Date(draft.startsAt).toISOString(),
    endsAt: new Date(draft.endsAt).toISOString()
  };
}

function errorMessage(cause: unknown): string {
  return cause instanceof CouponApiError ? cause.message : "Không thể xử lý mã giảm giá; vui lòng thử lại.";
}

export function CouponWorkspace() {
  const { session } = useEmployeeSession();
  const canManage = hasGlobalPermission(session, "PROMOTION_MANAGE");
  const [items, setItems] = useState<AdminCoupon[]>([]);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [editing, setEditing] = useState<{ coupon?: AdminCoupon; draft: CouponDraft } | null>(null);
  const [pausing, setPausing] = useState<AdminCoupon | null>(null);
  const [pauseReason, setPauseReason] = useState("");
  const [saving, setSaving] = useState(false);
  const requestSequence = useRef(0);

  const load = useCallback(async (nextOffset: number) => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setError(null);
    try {
      const result = await couponService.list(PAGE_SIZE, nextOffset);
      if (sequence !== requestSequence.current) return;
      setItems(result.items);
      setOffset(result.offset);
    } catch (cause) {
      if (sequence !== requestSequence.current) return;
      setItems([]);
      setError(errorMessage(cause));
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(() => load(0));
  }, [load]);

  async function submitCoupon(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editing) return;
    setSaving(true);
    setError(null);
    try {
      const input = draftToInput(editing.draft);
      const saved = editing.coupon
        ? await couponService.update(editing.coupon.id, input)
        : await couponService.create(input);
      setEditing(null);
      setNotice(editing.coupon ? `Đã cập nhật mã ${saved.code}.` : `Đã tạo mã nháp ${saved.code}.`);
      await load(offset);
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  async function publish(coupon: AdminCoupon) {
    setSaving(true);
    setError(null);
    try {
      const saved = await couponService.publish(coupon.id);
      setNotice(`Mã ${saved.code}: ${COUPON_STATUS_LABELS[saved.status]}.`);
      await load(offset);
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  async function submitPause(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!pausing) return;
    setSaving(true);
    setError(null);
    try {
      const saved = await couponService.pause(pausing.id, pauseReason.trim());
      setPausing(null);
      setPauseReason("");
      setNotice(`Đã tạm dừng mã ${saved.code}.`);
      await load(offset);
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setSaving(false);
    }
  }

  const hasMore = items.length === PAGE_SIZE;

  return <main className="admin-page">
    <header className="admin-page-header">
      <div>
        <nav>Kinh doanh<span>/</span>Mã giảm giá</nav>
        <h1>Mã giảm giá</h1>
        <p>Tạo mã nháp, chỉnh sửa khi còn nháp, rồi phát hành hoặc tạm dừng. Mã đã phát hành không sửa trực tiếp được.</p>
      </div>
      {canManage && <div className="admin-page-actions">
        <button className="admin-primary-button" type="button" onClick={() => setEditing({ draft: emptyDraft() })}>Tạo mã giảm giá</button>
      </div>}
    </header>

    {notice && <p className="admin-inline-error" role="status">{notice}</p>}
    {error && <p className="admin-inline-error" role="alert">{error}</p>}
    {!canManage && <p className="admin-inline-error" role="note">Bạn chỉ có quyền xem. Cần PROMOTION_MANAGE (GLOBAL) để tạo, sửa, phát hành hoặc tạm dừng mã.</p>}

    <section className="admin-list-card">
      <div className="admin-table-meta">
        <span>{loading ? "Đang tải…" : `${items.length} mã trên trang này`}</span>
        <button className="admin-filter-reset" type="button" onClick={() => void load(offset)} disabled={loading}>Tải lại</button>
      </div>
      {loading ? <div className="admin-empty"><h3>Đang tải mã giảm giá</h3></div>
        : items.length === 0 ? <div className="admin-empty"><h3>Chưa có mã giảm giá</h3><p>{canManage ? "Tạo mã nháp đầu tiên để bắt đầu." : "Chưa có mã nào được tạo."}</p></div>
        : <div className="admin-table-wrap"><table className="admin-table">
          <thead><tr>
            <th>Mã</th><th>Ưu đãi</th><th>Đơn tối thiểu</th><th>Lượt dùng</th>
            <th>Hiệu lực</th><th>Trạng thái</th><th>Cập nhật</th><th>Thao tác</th>
          </tr></thead>
          <tbody>{items.map((coupon) => <tr key={coupon.id}>
            <td><strong>{coupon.code}</strong><small>{COUPON_DISCOUNT_LABELS[coupon.discountType]}</small></td>
            <td>{discountLabel(coupon)}</td>
            <td>{money.format(coupon.minimumOrderAmount)}</td>
            <td>{coupon.maxRedemptions ?? "Không giới hạn"}{coupon.maxRedemptionsPerCustomer ? <small>{coupon.maxRedemptionsPerCustomer}/khách</small> : null}</td>
            <td>{dateTime.format(new Date(coupon.startsAt))}<small>đến {dateTime.format(new Date(coupon.endsAt))}</small></td>
            <td><span className="admin-status">{COUPON_STATUS_LABELS[coupon.status]}</span></td>
            <td>{dateTime.format(new Date(coupon.updatedAt))}</td>
            <td>{canManage && <>
              {coupon.status === "DRAFT" && <button className="admin-filter-reset" type="button" disabled={saving} onClick={() => setEditing({ coupon, draft: draftFromCoupon(coupon) })}>Sửa</button>}
              {(coupon.status === "DRAFT" || coupon.status === "PAUSED") && <button className="admin-filter-reset" type="button" disabled={saving} onClick={() => void publish(coupon)}>{coupon.status === "PAUSED" ? "Kích hoạt lại" : "Phát hành"}</button>}
              {(coupon.status === "ACTIVE" || coupon.status === "SCHEDULED") && <button className="admin-filter-reset" type="button" disabled={saving} onClick={() => setPausing(coupon)}>Tạm dừng</button>}
            </>}</td>
          </tr>)}</tbody>
        </table></div>}
      <footer className="admin-pagination">
        <span>Trang {Math.floor(offset / PAGE_SIZE) + 1}</span>
        <div>
          <button type="button" aria-label="Trang trước" disabled={loading || offset === 0} onClick={() => void load(Math.max(0, offset - PAGE_SIZE))}>‹</button>
          <button type="button" aria-label="Trang sau" disabled={loading || !hasMore} onClick={() => void load(offset + PAGE_SIZE)}>›</button>
        </div>
      </footer>
    </section>

    {editing && <div className="admin-modal-backdrop">
      <section className="admin-modal wide" role="dialog" aria-modal="true" aria-label={editing.coupon ? "Sửa mã giảm giá" : "Tạo mã giảm giá"}>
        <header>
          <div><h2>{editing.coupon ? `Sửa mã ${editing.coupon.code}` : "Tạo mã giảm giá"}</h2><p>Mã mới ở trạng thái nháp; phát hành khi đã sẵn sàng.</p></div>
          <button type="button" aria-label="Đóng" onClick={() => setEditing(null)}>×</button>
        </header>
        <form className="admin-action-form" onSubmit={(event) => void submitCoupon(event)}>
          <div className="admin-form-grid">
            <label>Mã giảm giá<input required minLength={3} maxLength={64} pattern="[A-Za-z0-9_-]{3,64}" value={editing.draft.code} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, code: event.target.value } })} placeholder="HUE10" /><small>3–64 ký tự A-Z, 0-9, _ hoặc -</small></label>
            <label>Loại giảm<select value={editing.draft.discountType} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, discountType: event.target.value as CouponDiscountType } })}>
              <option value="PERCENTAGE">Giảm theo phần trăm</option>
              <option value="FIXED_AMOUNT">Giảm số tiền cố định</option>
              <option value="FREE_SHIPPING">Miễn phí vận chuyển</option>
            </select></label>
            <label>{editing.draft.discountType === "PERCENTAGE" ? "Phần trăm giảm" : "Số tiền giảm (VND)"}
              <input type="number" min={editing.draft.discountType === "PERCENTAGE" ? 1 : 1} max={editing.draft.discountType === "PERCENTAGE" ? 100 : undefined} required={editing.draft.discountType !== "FREE_SHIPPING"} disabled={editing.draft.discountType === "FREE_SHIPPING"} value={editing.draft.discountType === "FREE_SHIPPING" ? "0" : editing.draft.discountValue} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, discountValue: event.target.value } })} /></label>
            <label>Giảm tối đa (VND)<input type="number" min={1} value={editing.draft.maxDiscountAmount} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, maxDiscountAmount: event.target.value } })} placeholder="Để trống nếu không giới hạn" /></label>
            <label>Đơn tối thiểu (VND)<input type="number" min={0} required value={editing.draft.minimumOrderAmount} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, minimumOrderAmount: event.target.value } })} /></label>
            <label>Tổng lượt dùng<input type="number" min={1} value={editing.draft.maxRedemptions} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, maxRedemptions: event.target.value } })} placeholder="Để trống nếu không giới hạn" /></label>
            <label>Lượt dùng mỗi khách<input type="number" min={1} value={editing.draft.maxRedemptionsPerCustomer} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, maxRedemptionsPerCustomer: event.target.value } })} placeholder="Để trống nếu không giới hạn" /></label>
            <label>Bắt đầu<input type="datetime-local" required value={editing.draft.startsAt} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, startsAt: event.target.value } })} /></label>
            <label>Kết thúc<input type="datetime-local" required value={editing.draft.endsAt} onChange={(event) => setEditing({ ...editing, draft: { ...editing.draft, endsAt: event.target.value } })} /></label>
          </div>
          <footer>
            <button className="admin-secondary-button" type="button" onClick={() => setEditing(null)} disabled={saving}>Hủy</button>
            <button className="admin-primary-button" type="submit" disabled={saving}>{saving ? "Đang lưu…" : editing.coupon ? "Lưu thay đổi" : "Tạo mã nháp"}</button>
          </footer>
        </form>
      </section>
    </div>}

    {pausing && <div className="admin-modal-backdrop">
      <section className="admin-modal" role="dialog" aria-modal="true" aria-label="Tạm dừng mã giảm giá">
        <header>
          <div><h2>Tạm dừng mã {pausing.code}</h2><p>Khách hàng sẽ không dùng được mã này cho tới khi kích hoạt lại.</p></div>
          <button type="button" aria-label="Đóng" onClick={() => setPausing(null)}>×</button>
        </header>
        <form className="admin-action-form" onSubmit={(event) => void submitPause(event)}>
          <label>Lý do tạm dừng<textarea required maxLength={500} value={pauseReason} onChange={(event) => setPauseReason(event.target.value)} placeholder="Ví dụ: hết ngân sách chương trình" /></label>
          <footer>
            <button className="admin-secondary-button" type="button" onClick={() => setPausing(null)} disabled={saving}>Hủy</button>
            <button className="admin-primary-button danger" type="submit" disabled={saving}>{saving ? "Đang tạm dừng…" : "Tạm dừng mã"}</button>
          </footer>
        </form>
      </section>
    </div>}
  </main>;
}
