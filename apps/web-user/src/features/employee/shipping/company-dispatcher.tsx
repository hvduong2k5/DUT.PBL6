"use client";

import { useCallback, useRef, useState, type FormEvent } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { adminAccessService } from "../access/service";
import type { EmployeeAccessSummary } from "../access/types";
import { adminShippingService } from "./service";
import { companyRequest, CompanyApiError } from "./company-delivery";
import { assignmentPayload, loadDispatchSnapshot, validDispatchUuid } from "./company-dispatch";
import {
  beforeHandover,
  driverChoices,
  employeeName,
  internalShipments,
  localTime,
  publicError,
  readable,
  verifyDriver,
} from "./company-view";
import { Empty, Icon, TripPage, TripStatus, useRead } from "./company-ui";
import s from "./company.module.css";

const readShipments = async () => internalShipments((await adminShippingService.shipments()).items);
const readTeam = async () => (await adminAccessService.list()).items;
const empty = async () => [];

export function CompanyDispatcher() {
  const [revision, setRevision] = useState(0);
  const [busy, setBusy] = useState(false);
  return (
    <TripPage title="Điều phối giao hàng" busy={busy} refresh={() => setRevision((v) => v + 1)}>
      <DispatchBoard key={revision} busy={busy} setBusy={setBusy} />
    </TripPage>
  );
}

function DispatchBoard({ busy, setBusy }: { busy: boolean; setBusy: (value: boolean) => void }) {
  const { employee } = useEmployeeSession();
  const global = (code: string) =>
    employee.permissionGrants?.some(
      (grant) => grant.permissionCode === code && grant.scopeType === "GLOBAL" && !grant.scopeId,
    );
  const canList = global("SHIPMENT_VIEW");
  const canReadTeam = global("USER_VIEW");
  const shipments = useRead(canList ? readShipments : empty, "Chưa tải được danh sách vận đơn.");
  const team = useRead(canReadTeam ? readTeam : empty, "Chưa tải được danh sách nhân viên.");
  const [selected, select] = useState("");
  const [query, search] = useState("");
  const [waiting, setWaiting] = useState(false);
  const input = query.trim().toLowerCase();
  const matches = shipments.data?.filter(
    (item) =>
      (!waiting || beforeHandover(item.status)) &&
      [item.shipmentNumber, item.trackingCode].some((v) => v?.toLowerCase().includes(input)),
  );
  const item = matches?.find((row) => row.shipmentId === selected) ?? matches?.[0];
  // Dispatch-only accounts may still open a known shipment under their assignment grant.
  const lookup = !canList || !!shipments.error;
  const id = lookup ? selected : item?.shipmentId;
  return (
    <div className={s.grid}>
      <section className={s.queue} aria-label="Chọn vận đơn">
        <h2>
          <Icon name="truck" /> Vận đơn nội bộ {matches && !lookup && <small>{matches.length}</small>}
        </h2>
        {lookup ? (
          <form
            className={s.lookup}
            onSubmit={(e) => {
              e.preventDefault();
              select(input);
            }}
          >
            <p>{shipments.error || "Bạn có thể tra cứu từng vận đơn nội bộ."}</p>
            <label>
              Mã tra cứu vận đơn
              <input
                required
                placeholder="Mã định danh đầy đủ"
                value={query}
                disabled={busy}
                onChange={(e) => {
                  search(e.target.value);
                  select("");
                }}
              />
            </label>
            {input && !validDispatchUuid(input) && <p>Nhập mã định danh vận đơn đầy đủ để tra cứu.</p>}
            <button className={s.secondary} disabled={busy || !validDispatchUuid(input)}>
              Tra cứu
            </button>
          </form>
        ) : (
          <>
            <label className={s.search}>
              <Icon name="search" />
              <input
                type="search"
                disabled={busy}
                aria-label="Tìm vận đơn"
                placeholder="Tìm mã vận đơn, mã theo dõi"
                value={query}
                onChange={(e) => search(e.target.value)}
              />
            </label>
            <div className={s.tabs}>
              <button disabled={busy} aria-pressed={!waiting} onClick={() => setWaiting(false)}>
                Tất cả
              </button>
              <button disabled={busy} aria-pressed={waiting} onClick={() => setWaiting(true)}>
                Chờ bàn giao
              </button>
            </div>
            <div className={s.rows}>
              {matches?.map((row) => (
                <button
                  key={row.shipmentId}
                  disabled={busy}
                  aria-pressed={id === row.shipmentId}
                  onClick={() => select(row.shipmentId)}
                >
                  <strong>{row.shipmentNumber}</strong>
                  <Icon name="arrow" />
                  <span>{localTime(row.updatedAt)}</span>
                  <TripStatus status={row.status} />
                </button>
              ))}
              {!matches && <p role="status">Đang tải vận đơn…</p>}
              {matches?.length === 0 && <p>Không có vận đơn phù hợp.</p>}
            </div>
          </>
        )}
      </section>
      {id ? (
        <Assignment
          key={id}
          id={id}
          canHandover={!!global("FULFILLMENT_TASK_SEAL") && !!global("SHIPMENT_ASSIGN")}
          operator={employee.principalId}
          number={item?.shipmentNumber}
          status={item?.status}
          people={team.data}
          teamError={canReadTeam ? team.error : "Bạn cần quyền xem nhân viên để phân công."}
          busy={busy}
          setBusy={setBusy}
        />
      ) : (
        <Empty title={shipments.data || lookup ? "Chọn vận đơn để xem phân công" : "Đang tải vận đơn…"}>
          <p>Chỉ điều phối chuyến nội bộ đã trả trước và chưa bàn giao cho tài xế.</p>
        </Empty>
      )}
    </div>
  );
}

function Assignment({
  canHandover,
  operator,
  id,
  number,
  status,
  people,
  teamError,
  busy,
  setBusy,
}: {
  canHandover: boolean;
  operator: string;
  id: string;
  number?: string;
  status?: string;
  people?: EmployeeAccessSummary[];
  teamError?: string;
  busy: boolean;
  setBusy: (value: boolean) => void;
}) {
  const [updated, setUpdated] = useState<Awaited<ReturnType<typeof loadDispatchSnapshot>>>();
  const [notice, announce] = useState("");
  const [error, fail] = useState("");
  const [driver, setDriver] = useState("");
  const [reason, setReason] = useState("");
  const [locked, lock] = useState(false);
  const pending = useRef<{ signature: string; key: string } | null>(null);
  const read = useCallback(() => loadDispatchSnapshot(id), [id]);
  const snapshot = useRead(read, "Không thể tải phân công. Hãy làm mới danh sách.");
  const data = updated ?? snapshot.data;
  const current = data?.current;
  const name = (personId: string) => employeeName(people?.find((p) => p.accountId === personId));
  const choices = driverChoices(people ?? [], current?.driver_id);
  const [handed, setHanded] = useState(false);
  const editable = !handed && (!status || beforeHandover(status));
  const valid =
    choices.some((p) => p.id === driver) &&
    !!reason.trim() &&
    !Array.from(reason).some((c) => c.charCodeAt(0) < 32 || (c.charCodeAt(0) >= 127 && c.charCodeAt(0) <= 159));
  async function save(e: FormEvent) {
    e.preventDefault();
    if (!editable || !data || locked || busy || !valid) return;
    fail("");
    announce("");
    setBusy(true);
    try {
      if (!verifyDriver(await adminAccessService.detail(driver), driver)) {
        fail("Nhân viên này chưa đủ quyền nhận chuyến. Hãy chọn người khác.");
        return;
      }
      const body = assignmentPayload(driver, current?.version ?? 0, reason.trim());
      const signature = JSON.stringify(body);
      if (pending.current?.signature !== signature) pending.current = { signature, key: crypto.randomUUID() };
      await companyRequest(`/${id}/assignment`, body, pending.current.key);
      pending.current = null;
      announce("Đã lưu phân công. Chờ tài xế nhận chuyến.");
      try {
        setUpdated(await loadDispatchSnapshot(id));
        setDriver("");
        setReason("");
      } catch {
        lock(true);
        fail("Đã lưu nhưng chưa tải được lịch sử mới. Hãy làm mới danh sách.");
      }
    } catch (cause) {
      if (cause instanceof CompanyApiError && cause.status === 409) lock(true);
      fail(publicError(cause, "Chưa xác nhận được phân công. Hãy thử lại với cùng thông tin."));
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className={s.detail}>
      <section className={s.panel}>
        <div className={s.summary}>
          <div>
            <small>Vận đơn</small>
            <h2>{number || "Giao nội bộ"}</h2>
          </div>
          {status && <TripStatus status={handed ? "HANDED_OVER" : status} />}
        </div>
        {snapshot.error && (
          <p className={s.error} role="alert">
            {snapshot.error}
          </p>
        )}
        {!data && !snapshot.error && <p role="status">Đang tải phân công…</p>}
        {data && (
          <>
            <div className={s.person}>
              <span className={s.avatar}>
                <Icon name="person" />
              </span>
              <div>
                <small>Tài xế phụ trách</small>
                <strong>{current ? name(current.driver_id) : "Chưa phân công"}</strong>
              </div>
              {current && <time dateTime={current.assigned_at}>{localTime(current.assigned_at)}</time>}
            </div>
            {notice && (
              <p className={s.success} role="status">
                {notice}
              </p>
            )}
            {editable && current && canHandover && current.shipment_revision && (
              <WarehouseHandover
                key={current.version}
                id={id}
                version={current.version}
                revision={current.shipment_revision}
                accepted={current.accepted === true}
                self={current.driver_id === operator}
                busy={busy || locked}
                setBusy={setBusy}
                conflict={() => lock(true)}
                done={() => {
                  setHanded(true);
                  fail("");
                  announce("Đã bàn giao kiện hàng. Tài xế có thể bắt đầu vận chuyển.");
                }}
              />
            )}
            {!editable ? (
              <p>Chuyến này không còn trong thời gian phân công.</p>
            ) : teamError ? (
              <p role="alert" className={s.error}>
                {teamError}
              </p>
            ) : !people ? (
              <p role="status">Đang tải danh sách tài xế…</p>
            ) : !choices.length ? (
              <p>Chưa có tài xế {current ? "khác " : ""}đủ điều kiện để phân công.</p>
            ) : (
              <form className={s.form} onSubmit={save}>
                <label>
                  {current ? "Tài xế thay thế" : "Tài xế nhận chuyến"}
                  <select
                    required
                    disabled={busy || locked}
                    value={driver}
                    onChange={(e) => setDriver(e.target.value)}
                  >
                    <option value="">Chọn tài xế</option>
                    {choices.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.label}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  {current ? "Lý do đổi tài xế" : "Lý do phân công"}
                  <input
                    required
                    disabled={busy || locked}
                    maxLength={500}
                    value={reason}
                    placeholder="Ví dụ, phụ trách tuyến An Cựu"
                    onChange={(e) => setReason(e.target.value)}
                  />
                </label>
                <div className={s.actions}>
                  <button disabled={busy || locked || !valid} className={s.primary}>
                    {busy ? "Đang lưu…" : current ? "Đổi tài xế" : "Phân công tài xế"}
                    <Icon name="arrow" />
                  </button>
                </div>
              </form>
            )}
            {error && (
              <p role="alert" className={s.error}>
                {error}
              </p>
            )}
          </>
        )}
      </section>
      {data && (
        <section className={s.panel}>
          <h2>
            <Icon name="clock" /> Lịch sử phân công
          </h2>
          {!data.history.items.length ? (
            <p>Chưa có lần phân công nào.</p>
          ) : (
            <ol className={s.history}>
              {[...data.history.items]
                .sort((a, b) => b.version - a.version)
                .map((entry) => (
                  <li key={entry.event_id}>
                    <time dateTime={entry.assigned_at}>{localTime(entry.assigned_at)}</time>
                    <strong>
                      {entry.previous_driver_id
                        ? `Đổi từ ${name(entry.previous_driver_id)} sang `
                        : "Phân công cho "}
                      {name(entry.driver_id)}
                    </strong>
                    <p>{readable(entry.reason)}</p>
                    <small>Người điều phối · {name(entry.assigned_by)}</small>
                  </li>
                ))}
            </ol>
          )}
        </section>
      )}
    </div>
  );
}

function WarehouseHandover({
  id, version, revision, accepted, self, busy, setBusy, conflict, done,
}: {
  id: string;
  version: number;
  revision: number;
  accepted: boolean;
  self: boolean;
  busy: boolean;
  setBusy: (value: boolean) => void;
  conflict: () => void;
  done: () => void;
}) {
  const [seal, setSeal] = useState("");
  const [error, setError] = useState("");
  const pending = useRef<{ seal: string; key: string } | null>(null);
  async function submit(event: FormEvent) {
    event.preventDefault();
    const code = seal.trim();
    if (!accepted || self || busy || !code) return;
    if (pending.current?.seal !== code) pending.current = { seal: code, key: crypto.randomUUID() };
    setBusy(true);
    setError("");
    try {
      const result = await companyRequest<{ shipment_id: string; status: string; assignment_version: number }>(
        `/${id}/handover`,
        { assignment_version: version, expected_revision: revision, seal_code: code },
        pending.current.key,
      );
      if (result.shipment_id !== id || result.assignment_version !== version || result.status !== "HANDED_OVER") {
        throw new Error("Unexpected handover response");
      }
      pending.current = null;
      done();
    } catch (cause) {
      if (cause instanceof CompanyApiError && cause.status === 409) {
        conflict();
        setError("Phân công hoặc vận đơn đã thay đổi. Hãy làm mới trước khi bàn giao.");
      } else if (cause instanceof CompanyApiError && cause.status === 422) {
        setError("Hãy kiểm tra mã niêm phong và điều kiện bàn giao của kiện hàng.");
      } else {
        setError(publicError(cause, "Chưa xác nhận được kết quả. Thử lại với cùng mã niêm phong."));
      }
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className={s.handover} aria-label="Bàn giao tại kho">
      <h3>Bàn giao tại kho</h3>
      {!accepted ? (
        <p>Chờ tài xế nhận chuyến. Bấm “Làm mới” để kiểm tra lại.</p>
      ) : self ? (
        <p>Cần một nhân viên kho khác xác nhận bàn giao cho bạn.</p>
      ) : (
        <form onSubmit={submit}>
          <label>Mã niêm phong
            <input value={seal} autoComplete="off" maxLength={128} required disabled={busy}
              placeholder="Nhập mã trên kiện hàng" onChange={(event) => setSeal(event.target.value)} />
          </label>
          <button type="submit" className={s.primary} disabled={busy || !seal.trim()}>Xác nhận bàn giao</button>
        </form>
      )}
      {error && <p role="alert" className={s.error}>{error}</p>}
    </section>
  );
}
