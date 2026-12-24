"use client";

import { useCallback, useRef, useState } from "react";
import {
  CompanyApiError,
  companyRequest,
  nextCompanyStatuses,
  type CompanyDetail,
  type CompanyList,
} from "./company-delivery";
import { beforeHandover, publicError, readable } from "./company-view";
import { Empty, Icon, TripPage, TripStatus, useRead } from "./company-ui";
import s from "./company.module.css";

const actions: Record<string, string> = {
  IN_TRANSIT: "Bắt đầu vận chuyển",
  OUT_FOR_DELIVERY: "Bắt đầu giao",
  DELIVERED: "Xác nhận đã giao",
  DELIVERY_FAILED: "Báo giao thất bại",
  RETURNING: "Chuyển hoàn",
  RETURNED: "Xác nhận đã hoàn",
};
const pageSize = 50;

export function CompanyWorkbench() {
  const [offset, setOffset] = useState(0);
  const [revision, reload] = useState(0);
  const [busy, setBusy] = useState(false);
  return (
    <TripPage title="Chuyến giao của tôi" driver busy={busy} refresh={() => reload((v) => v + 1)}>
      <MyTrips key={offset + "-" + revision} offset={offset} setOffset={setOffset} busy={busy} setBusy={setBusy} />
    </TripPage>
  );
}

function MyTrips({
  offset,
  setOffset,
  busy,
  setBusy,
}: {
  offset: number;
  setOffset: (value: number) => void;
  busy: boolean;
  setBusy: (value: boolean) => void;
}) {
  const read = useCallback(() => companyRequest<CompanyList>(`?limit=${pageSize}&offset=${offset}`), [offset]);
  const { data: list, error } = useRead(read, "Chưa tải được các chuyến giao của bạn. Hãy làm mới.");
  const [selected, select] = useState("");
  const [changes, setChanges] = useState<Record<string, Pick<CompanyDetail, "accepted" | "status">>>({});
  if (error)
    return (
      <p role="alert" className={s.error}>
        {error}
      </p>
    );
  if (!list) return <Empty title="Đang tải chuyến giao…" />;
  if (!list.items.length && !offset)
    return (
      <Empty title="Bạn chưa có chuyến giao">
        <p>Chuyến mới sẽ xuất hiện tại đây khi điều phối viên phân công cho bạn.</p>
      </Empty>
    );
  return (
    <div className={s.grid}>
      <section className={s.queue} aria-label="Chuyến được phân công">
        <h2>
          <Icon name="truck" /> Danh sách chuyến <small>{list.total}</small>
        </h2>
        <div className={s.rows}>
          {list.items.map((item) => {
            const state = changes[item.shipment_id] ?? item;
            return (
              <button
                key={item.shipment_id}
                disabled={busy}
                aria-pressed={selected === item.shipment_id}
                onClick={() => select(item.shipment_id)}
              >
                <strong>{item.shipment_number}</strong>
                <Icon name="arrow" />
                <span>{state.accepted ? "Đã nhận chuyến" : "Chưa nhận chuyến"}</span>
                <TripStatus status={state.status} />
              </button>
            );
          })}
        </div>
        {(offset > 0 || list.total > list.items.length) && (
          <div className={s.pager}>
            <button className={s.secondary} disabled={busy || !offset} onClick={() => setOffset(offset - pageSize)}>
              Trang trước
            </button>
            <button
              className={s.secondary}
              disabled={busy || offset >= 10000 || offset + list.items.length >= list.total}
              onClick={() => setOffset(offset + pageSize)}
            >
              Trang sau
            </button>
          </div>
        )}
      </section>
      {selected ? (
        <TripDetail
          key={selected}
          id={selected}
          busy={busy}
          setBusy={setBusy}
          onChange={({ accepted, status }) => setChanges((prev) => ({ ...prev, [selected]: { accepted, status } }))}
        />
      ) : (
        <Empty title="Chọn chuyến giao">
          <p>Xem nơi giao, thông tin người nhận và bước tiếp theo.</p>
        </Empty>
      )}
    </div>
  );
}

function TripDetail({
  id,
  busy,
  setBusy,
  onChange,
}: {
  id: string;
  busy: boolean;
  setBusy: (value: boolean) => void;
  onChange: (detail: CompanyDetail) => void;
}) {
  const read = useCallback(() => companyRequest<CompanyDetail>(`/${id}`), [id]);
  const snapshot = useRead(read, "Chưa tải được chi tiết chuyến. Hãy làm mới.");
  const [updated, setUpdated] = useState<CompanyDetail>();
  const [reason, setReason] = useState("");
  const [error, fail] = useState("");
  const [notice, announce] = useState("");
  const [locked, lock] = useState(false);
  const pending = useRef<{ signature: string; key: string } | null>(null);
  const detail = updated ?? snapshot.data;
  async function act(status?: string) {
    if (!detail || detail.shipment_id !== id || busy || locked) return;
    if (
      status
        ? !detail.accepted || !nextCompanyStatuses(detail.status).includes(status) || !reason.trim()
        : detail.accepted || !beforeHandover(detail.status)
    )
      return;
    const path = `/${id}/${status ? "progress" : "accept"}`;
    const body = status
      ? {
          assignment_version: detail.assignment_version,
          expected_revision: detail.revision,
          status,
          reason: reason.trim(),
        }
      : { expected_version: detail.assignment_version };
    const signature = path + JSON.stringify(body);
    if (pending.current?.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
    setBusy(true);
    fail("");
    announce("");
    try {
      await companyRequest(path, body, pending.current.key);
      pending.current = null;
      const next = await read();
      setUpdated(next);
      onChange(next);
      setReason("");
      announce(status ? "Đã cập nhật chuyến giao." : "Bạn đã nhận chuyến.");
    } catch (cause) {
      if (!pending.current || (cause instanceof CompanyApiError && [403, 404, 409].includes(cause.status)))
        lock(true);
      fail(
        pending.current
          ? publicError(cause, "Chưa xác nhận được kết quả. Hãy thử lại với cùng nội dung.")
          : "Đã lưu nhưng chưa tải được trạng thái mới. Hãy làm mới danh sách.",
      );
    } finally {
      setBusy(false);
    }
  }
  if (snapshot.error)
    return (
      <p role="alert" className={s.error}>
        {snapshot.error}
      </p>
    );
  if (!detail) return <Empty title="Đang tải chi tiết…" />;
  if (detail.shipment_id !== id)
    return (
      <p role="alert" className={s.error}>
        Dữ liệu chuyến không khớp. Hãy làm mới.
      </p>
    );
  const { recipient, parcel, status, accepted } = detail;
  const next = nextCompanyStatuses(status);
  return (
    <section className={s.panel} aria-label="Chi tiết chuyến">
      <div className={s.summary}>
        <div>
          <small>Vận đơn</small>
          <h2>{detail.shipment_number}</h2>
        </div>
        <TripStatus status={status} />
      </div>
      <div className={s.person}>
        <span className={s.avatar}>
          <Icon name="person" />
        </span>
        <div>
          <small>Người nhận</small>
          <strong>{recipient.name}</strong>
        </div>
        <a href={`tel:${recipient.phone}`}>{recipient.phone}</a>
      </div>
      <div className={s.info}>
        <Icon name="pin" />
        {[recipient.street, recipient.ward, recipient.district, recipient.province].filter(Boolean).join(", ")}
      </div>
      <div className={s.info}>
        <Icon name="box" />
        {[parcel.weight_grams.toLocaleString("vi-VN") + " g", readable(detail.tracking_code)]
          .filter(Boolean)
          .join(" · ")}
      </div>
      {notice && (
        <p className={s.success} role="status">
          {notice}
        </p>
      )}
      {error && (
        <p className={s.error} role="alert">
          {error}
        </p>
      )}
      {!accepted &&
        (beforeHandover(status) ? (
          <button disabled={busy || locked} className={s.primary} onClick={() => void act()}>
            Nhận chuyến <Icon name="arrow" />
          </button>
        ) : (
          <p>Chuyến chưa được nhận trước bàn giao. Hãy liên hệ điều phối viên.</p>
        ))}
      {accepted && beforeHandover(status) && (
        <p>Đang chờ kho bàn giao. Bạn có thể bắt đầu vận chuyển sau khi nhận hàng từ kho.</p>
      )}
      {accepted && next.length > 0 && (
        <div className={s.form}>
          <label>
            Ghi chú giao hàng
            <textarea
              maxLength={500}
              disabled={busy || locked}
              value={reason}
              placeholder="Ghi kết quả hoặc lý do cập nhật"
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <div className={s.actions}>
            {next.map((action, index) => (
              <button
                key={action}
                className={index ? s.secondary : s.primary}
                disabled={busy || locked || !reason.trim()}
                onClick={() => void act(action)}
              >
                {actions[action]}
              </button>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
