"use client";

import { useEffect, useRef, useState } from "react";
import { adminPaymentService, codService, type CodRow } from "./service";
import { AdminPaymentApiError } from "./types";
import styles from "./cod.module.css";

const money = new Intl.NumberFormat("vi-VN", { style: "currency", currency: "VND" });
const otp = "/api/auth/oidc/step-up?returnUrl=%2Fadmin%2Fpayments";
function errorText(error: unknown) {
  if (error instanceof AdminPaymentApiError) {
    if (error.status === 401) return "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại.";
    if (error.status === 403) return "Kiểm tra quyền đối soát và xác thực lại OTP.";
    if (error.status === 409) return "Đơn đã thay đổi hoặc mã chứng từ đã được dùng. Hãy kiểm tra danh sách.";
    if (error.status === 422) return "Số tiền thu hộ chưa khớp với đơn hàng.";
    if (error.status === 400) return "Kiểm tra lại dữ liệu chứng từ.";
  }
  return "Chưa xác minh được kết quả. Thử lại với cùng chứng từ.";
}

export function CodReconciliation({ canResolve }: { canResolve: boolean }) {
  const [page, setPage] = useState(1);
  const [revision, setRevision] = useState(0);
  const [rows, setRows] = useState<CodRow[]>([]);
  const [more, setMore] = useState(false);
  const [loading, setLoading] = useState(true);
  const [selected, setSelected] = useState<CodRow | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [fresh, setFresh] = useState(false);
  const refresh = () => setRevision(value => value + 1);
  useEffect(() => {
    let active = true;
    async function load() {
      setLoading(true);
      setError("");
      try {
        const [data, step] = await Promise.all([codService.list(page), adminPaymentService.stepUpStatus().catch(() => null)]);
        if (active) {
          setRows(data.items);
          setMore(data.has_more);
          setFresh(!!step?.stepUpFresh);
        }
      } catch (cause) {
        if (active) setError(errorText(cause));
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => { active = false; };
  }, [page, revision]);
  return <section className={styles.card} aria-labelledby="cod-heading">
    <header><div><h2 id="cod-heading">Đối soát thu hộ COD</h2><p>Đối chiếu từng vận đơn đã giao với chứng từ chuyển trả của hãng vận chuyển.</p></div>
      <button type="button" disabled={loading} onClick={refresh}>Tải lại</button>
    </header>
    {message && <p role="status" className={styles.success}>{message}</p>}
    {loading ? <p role="status">Đang tải đơn COD…</p> : error ? <p role="alert">{error}</p> : !rows.length ? <p>Chưa có đơn COD đã giao.</p> :
      <div className={styles.scroll}><table>
        <thead><tr><th>Đơn hàng</th><th>Ngày giao</th><th>Thu hộ</th><th>Trạng thái</th><th>Chứng từ</th></tr></thead>
        <tbody>{rows.map(row => <tr key={row.order_id}>
          <td><strong>{row.order_code}</strong><small>Vận đơn {row.shipment_id.slice(0,8)}</small></td>
          <td>{new Date(row.delivered_at).toLocaleDateString("vi-VN")}</td>
          <td>{money.format(row.amount_vnd)}</td>
          <td><span className={styles[row.state]}>{({ PENDING: "Chờ đối soát", BLOCKED: "Tạm giữ", CONFIRMED: "Đã đối soát" })[row.state]}</span></td>
          <td>{row.state === "PENDING" && canResolve ?
            fresh ? <button type="button" onClick={() => { setMessage(""); setSelected(row); }}>Đối soát</button> : <a href={otp}>Xác thực OTP để đối soát</a>
            : <>{row.reference ?? "—"}{row.recorded_at && <small>{new Date(row.recorded_at).toLocaleString("vi-VN")}</small>}</>}</td>
        </tr>)}</tbody>
      </table></div>}
    {(more || page > 1) && <footer><button disabled={loading || page === 1} onClick={() => setPage(page - 1)}>Trước</button>
      Trang {page}<button disabled={loading || !more} onClick={() => setPage(page + 1)}>Sau</button></footer>}
    {selected && <Statement row={selected} close={() => setSelected(null)} finish={notice => {
      setSelected(null); setMessage(notice); refresh();
    }} />}
  </section>;
}

function Statement({ row, close, finish }: { row: CodRow; close: () => void; finish: (text: string) => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const retry = useRef<{ signature: string; key: string } | null>(null);
  const [reference, setReference] = useState("");
  const [amount, setAmount] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [expired, setExpired] = useState(false);
  const matches = Number(amount) === row.amount_vnd;
  useEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);
  return <dialog ref={dialog} className={styles.dialog} aria-labelledby="cod-title" onCancel={event => { event.preventDefault(); if (!busy) close(); }}>
    <form onSubmit={async event => {
      event.preventDefault();
      if (!matches || busy) return;
      const signature = reference + "/" + amount;
      if (retry.current?.signature !== signature) retry.current = { signature, key: crypto.randomUUID() };
      setBusy(true); setError("");
      try {
        const result = await codService.settle(row, reference, Number(amount), retry.current.key);
        if (result.state !== "CONFIRMED") throw new Error();
        finish("Đã đối soát " + money.format(row.amount_vnd) + " cho đơn " + row.order_code + ".");
      } catch (cause) {
        if (cause instanceof AdminPaymentApiError && cause.status === 409) { finish(errorText(cause)); return; }
        setExpired(cause instanceof AdminPaymentApiError && cause.status === 403);
        setError(errorText(cause)); setBusy(false);
      }
    }}>
      <h2 id="cod-title">Đối soát đơn {row.order_code}</h2>
      <p>Vận đơn {row.shipment_id}</p>
      <strong>Cần đối chiếu {money.format(row.amount_vnd)}</strong>
      <label>Mã dòng chứng từ<input required disabled={busy} minLength={4} maxLength={64} pattern={String.raw`[A-Z0-9][A-Z0-9._\/\-]{3,63}`} value={reference} onChange={e => setReference(e.target.value.toUpperCase())} /></label>
      <label>Số tiền đã nhận (₫)<input required disabled={busy} inputMode="numeric" pattern="[0-9]+" maxLength={15} value={amount} onChange={e => setAmount(e.target.value)} /></label>
      {amount && !matches && <p role="alert">Số tiền chưa khớp. Hãy kiểm tra lại chứng từ.</p>}
      <label className={styles.check}><input type="checkbox" required disabled={busy} />Tôi đã kiểm tra chứng từ và xác nhận đã nhận đủ tiền.</label>
      {error && <p role="alert">{error} {expired && <a href={otp}>Xác thực OTP</a>}</p>}
      <footer><button type="button" disabled={busy} onClick={close}>Hủy</button>
        <button type="submit" className="admin-primary-button" disabled={busy || !matches || expired}>{busy ? "Đang ghi nhận…" : "Xác nhận đối soát"}</button></footer>
    </form>
  </dialog>;
}
