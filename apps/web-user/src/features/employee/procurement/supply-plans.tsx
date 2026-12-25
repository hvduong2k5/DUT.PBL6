"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { CommandError, createCommandRunner } from "./commands";
import type { RecordData } from "./forms";
import { ProcurementModal } from "./operations";

type Row = RecordData;
const text = (value: unknown) => typeof value === "string" || typeof value === "number" ? String(value) : "—";
const rows = (value: unknown): Row[] => Array.isArray(value) ? value.filter((item): item is Row => Boolean(item) && typeof item === "object" && !Array.isArray(item)) : [];
const STATUS: Record<string, string> = { DRAFT: "Bản nháp", PENDING_APPROVAL: "Chờ duyệt", APPROVED: "Đã duyệt", REJECTED: "Đã từ chối", CONVERTED: "Đã chuyển thành đơn mua hàng" };

async function read(path: string, signal?: AbortSignal): Promise<Row> {
  const response = await fetch(`/api/admin/procurement/${path}`, { credentials: "same-origin", cache: "no-store", signal });
  let payload: unknown;
  try { payload = await response.json(); } catch { throw new Error("Phản hồi không hợp lệ. Không hiển thị dữ liệu giả."); }
  const data = payload && typeof payload === "object" && !Array.isArray(payload) ? payload as Row : undefined;
  if (!response.ok) throw new Error(`${response.status === 401 ? "Vui lòng đăng nhập lại." : response.status === 403 ? "Thiếu quyền thu mua phù hợp." : response.status === 404 ? "Không tìm thấy kế hoạch." : "Không tải được dữ liệu."} ${data?.requestId ? `Mã yêu cầu: ${text(data.requestId)}` : ""}`);
  if (!data) throw new Error("Phản hồi không hợp lệ.");
  return data;
}

interface LineInput { material_id: string; forecast_quantity: string; on_hand_quantity: string; open_po_quantity: string; safety_stock: string; minimum_order_quantity: string; pack_size: string; lead_time_days: string }
const emptyLine = (): LineInput => ({ material_id: "", forecast_quantity: "", on_hand_quantity: "0", open_po_quantity: "0", safety_stock: "0", minimum_order_quantity: "0", pack_size: "", lead_time_days: "0" });

/** Supply-plan workspace: reads need PROCUREMENT_VIEW, writes MANAGE, approval
 * APPROVE (maker-checker enforced upstream). Signed grants decide access. */
export function SupplyPlans() {
  const { hasPermission, session } = useEmployeeSession();
  const view = hasPermission("PROCUREMENT_VIEW");
  const manage = hasPermission("PROCUREMENT_MANAGE");
  const approve = hasPermission("PROCUREMENT_APPROVE");
  const [items, setItems] = useState<Row[]>();
  const [offset, setOffset] = useState(0);
  const [reload, setReload] = useState(0);
  const [detail, setDetail] = useState<Row>();
  const [history, setHistory] = useState<{ revisions: Row[]; events: Row[] }>();
  const [preview, setPreview] = useState<Row>();
  const [message, setMessage] = useState(""); const [popupMessage, setPopupMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [reason, setReason] = useState("");
  const [supplierId, setSupplierId] = useState("");
  const [lines, setLines] = useState<LineInput[]>([emptyLine()]);
  const [createOpen, setCreateOpen] = useState(false); const [detailOpen, setDetailOpen] = useState(false); const [detailMessage, setDetailMessage] = useState("");
  const runner = useRef<ReturnType<typeof createCommandRunner> | null>(null);

  useEffect(() => {
    if (!view) return;
    const controller = new AbortController();
    void read(`supply-plans?limit=20&offset=${offset}`, controller.signal)
      .then((data) => { if (!controller.signal.aborted) setItems(rows(data.items)); })
      .catch((cause) => { if (!controller.signal.aborted) setMessage(cause instanceof Error ? cause.message : "Không tải được kế hoạch cung ứng."); });
    return () => controller.abort();
  }, [view, offset, reload]);

  if (!view) return null;

  async function command(path: string, payload: Row) {
    if (!runner.current) runner.current = createCommandRunner(window.sessionStorage, session?.employee.employeeId ?? "");
    return runner.current("POST", path, payload);
  }

  async function act(label: string, run: () => Promise<Row>) {
    if (busy) return;
    setBusy(true); setPopupMessage("");
    try {
      const result = await run();
      setMessage(`${label} thành công.`); setDetailMessage(`${label} thành công.`);
      setReload((value) => value + 1);
      if (detail && text(result.id) === text(detail.id)) await showDetail(text(detail.id));
      else if (result.id && result.snapshot) setDetail(result);
    } catch (cause) {
      const msg = cause instanceof CommandError || cause instanceof Error ? cause.message : `${label} chưa thành công.`; if (detailOpen) setDetailMessage(msg); else setMessage(msg);
    } finally { setBusy(false); }
  }

  async function showDetail(id: string) {
    setDetailOpen(true); setDetailMessage("Đang tải chi tiết…"); setHistory(undefined);
    try {
      const [plan, revisions, events] = await Promise.all([
        read(`supply-plans/${encodeURIComponent(id)}`),
        read(`supply-plans/${encodeURIComponent(id)}/revisions`),
        read(`supply-plans/${encodeURIComponent(id)}/status-history`),
      ]);
      setDetail(plan); setDetailMessage("");
      setHistory({ revisions: rows(revisions.items), events: rows(events.items) });
      setMessage("");
    } catch (cause) { setDetailMessage(cause instanceof Error ? cause.message : "Không tải được chi tiết."); }
  }

  function planPayload(form: FormData, expectedVersion?: number): Row {
    const asOf = (name: string) => new Date(String(form.get(name) ?? "")).toISOString();
    return {
      ...(expectedVersion ? { expected_version: expectedVersion } : {}),
      horizon_start: String(form.get("horizon_start") ?? ""),
      horizon_end: String(form.get("horizon_end") ?? ""),
      forecast_source: String(form.get("forecast_source") ?? ""),
      forecast_as_of: asOf("forecast_as_of"),
      inventory_source: String(form.get("inventory_source") ?? ""),
      inventory_as_of: asOf("inventory_as_of"),
      stale_after_minutes: Number(form.get("stale_after_minutes") ?? 0),
      policy_version: String(form.get("policy_version") ?? ""),
      lines: lines.map((line) => ({ ...line, lead_time_days: Number(line.lead_time_days || 0), ...(line.pack_size ? {} : { pack_size: undefined }) })),
    };
  }

  async function submitPlan(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const mode = ((event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null)?.value as "preview" | "create" | "revise" | undefined ?? "preview";
    const form = new FormData(event.currentTarget);
    const payload = planPayload(form, mode === "revise" && detail ? Number(detail.version) : undefined);
    if (mode === "preview") {
      if (busy) return;
      setBusy(true); setPopupMessage("");
      try {
        const response = await fetch("/api/admin/procurement/supply-plans/preview", {
          method: "POST", credentials: "same-origin", cache: "no-store",
          headers: { "Content-Type": "application/json", "Idempotency-Key": `supply-plan-preview-${crypto.randomUUID()}` },
          body: JSON.stringify(payload),
        });
        const data = await response.json().catch(() => undefined) as Row | undefined;
        if (!response.ok || !data) throw new Error(response.status === 403 ? "Thiếu quyền xem thu mua." : `Xem trước chưa thành công (${response.status}).`);
        setPreview(data); setPopupMessage("Đã tính xem trước; chưa lưu kế hoạch.");
      } catch (cause) { setPopupMessage(cause instanceof Error ? cause.message : "Xem trước chưa thành công."); }
      finally { setBusy(false); }
      return;
    }
    await act(mode === "create" ? "Tạo kế hoạch" : "Sửa kế hoạch", () =>
      command(mode === "create" ? "supply-plans" : `supply-plans/${text(detail?.id)}/revisions`, payload));
  }

  const snapshot = detail && typeof detail.snapshot === "object" && detail.snapshot ? detail.snapshot as Row : undefined;
  const snapshotLines = rows(snapshot?.lines);
  const previewLines = rows(preview?.lines);
  const lineTable = (data: Row[]) => data.length ? <table><thead><tr><th>Nguyên liệu</th><th>Dự báo</th><th>Tồn</th><th>Đang đặt mua</th><th>Nhu cầu ròng</th><th>Đề xuất đặt</th><th>Ngày đặt khuyến nghị</th></tr></thead>
    <tbody>{data.map((line, index) => <tr key={index}><td>{text(line.material_code)} {text(line.material_name)}</td><td>{text(line.forecast_quantity)}</td><td>{text(line.on_hand_quantity)}</td><td>{text(line.open_po_quantity)}</td><td>{text(line.net_requirement)}</td><td>{text(line.proposed_order_quantity)} {text(line.unit)}</td><td>{text(line.recommended_order_date)}</td></tr>)}</tbody></table> : <p>Chưa có dòng nguyên liệu.</p>;

  return <section aria-label="Kế hoạch cung ứng">
    <h2>Kế hoạch cung ứng</h2>
    <p>Dự báo nhu cầu nguyên liệu theo kỳ; người tạo/trình không tự duyệt được kế hoạch của mình.</p>
    {message && <p role="status">{message}</p>}
    <div className="proc-actions"><button type="button" disabled={busy} onClick={() => { setItems(undefined); setReload((value) => value + 1); }}>Tải lại</button><button type="button" disabled={busy} onClick={() => setCreateOpen(true)}>Tạo kế hoạch mới</button></div>
    {!items ? <p role="status">Đang tải kế hoạch…</p> : items.length === 0 ? <p>Chưa có kế hoạch cung ứng ở trang này.</p> : <>
      <table><caption>Kế hoạch cung ứng</caption>
        <thead><tr><th>Số kế hoạch</th><th>Trạng thái</th><th>Phiên bản</th><th>Kỳ</th><th>Chi tiết</th></tr></thead>
        <tbody>{items.map((row) => { const snap = typeof row.snapshot === "object" && row.snapshot ? row.snapshot as Row : {}; return <tr key={text(row.id)}><td>{text(row.number ?? row.id)}</td><td>{STATUS[text(row.status)] ?? text(row.status)}</td><td>{text(row.revision)}</td><td>{text(snap.horizon_start).slice(0, 10)} → {text(snap.horizon_end).slice(0, 10)}</td><td><button type="button" disabled={busy} onClick={() => void showDetail(text(row.id))}>Xem chi tiết</button></td></tr>; })}</tbody>
      </table>
      <button type="button" disabled={offset === 0} onClick={() => { setItems(undefined); setOffset((value) => Math.max(0, value - 20)); }}>Trang trước</button>
      <span> Trang {offset / 20 + 1} </span>
      <button type="button" disabled={items.length < 20} onClick={() => { setItems(undefined); setOffset((value) => value + 20); }}>Trang sau</button>
    </>}
    {detailOpen && <ProcurementModal title="Chi tiết kế hoạch cung ứng" onClose={() => setDetailOpen(false)}>{detailMessage && <p role="alert">{detailMessage}</p>}{detail && <article aria-label="Chi tiết kế hoạch cung ứng">
      <h3>{text(detail.number ?? detail.id)} — {STATUS[text(detail.status)] ?? text(detail.status)}</h3>
      <p>Phiên bản {text(detail.revision)} · Dữ liệu {text(detail.version)} · Nguồn dự báo {text(snapshot?.forecast_source)} · Nguồn tồn {text(snapshot?.inventory_source)} · Chính sách {text(snapshot?.policy_version)}</p>
      {Array.isArray(snapshot?.warnings) && snapshot.warnings.length > 0 && <p role="alert">Cảnh báo dữ liệu đầu vào: {snapshot.warnings.map((warning) => text(warning)).join("; ")}</p>}
      {lineTable(snapshotLines)}
      {history && <>
        <h4>Lịch sử trạng thái</h4>
        {history.events.length ? <ul>{history.events.map((event, index) => <li key={index}>{({CREATED:"Tạo",SUBMITTED:"Trình duyệt",APPROVED:"Duyệt",REJECTED:"Từ chối",CONVERTED:"Chuyển thành đơn mua hàng"} as Record<string,string>)[text(event.action)] ?? text(event.action)}: {STATUS[text(event.from_status)] ?? text(event.from_status)} → {STATUS[text(event.to_status)] ?? text(event.to_status)} · {text(event.created_at)}</li>)}</ul> : <p>Chưa có sự kiện trạng thái.</p>}
        <h4>Phiên bản đã lưu</h4>
        {history.revisions.length ? <ul>{history.revisions.map((revision, index) => <li key={index}>Phiên bản {text(revision.revision)} · {text(revision.created_at)}</li>)}</ul> : <p>Chưa có phiên bản lưu trữ.</p>}
      </>}
      <div className="proc-actions">
        {manage && detail.status === "DRAFT" && <button type="button" disabled={busy} onClick={() => void act("Trình duyệt", () => command(`supply-plans/${text(detail.id)}/submit`, {}))}>Trình duyệt</button>}
        {approve && detail.status === "PENDING_APPROVAL" && <>
          <button type="button" disabled={busy} onClick={() => void act("Duyệt kế hoạch", () => command(`supply-plans/${text(detail.id)}/approve`, {}))}>Duyệt</button>
          <label>Lý do từ chối <input value={reason} onChange={(event) => setReason(event.target.value)} required /></label>
          <button type="button" disabled={busy || !reason.trim()} onClick={() => void act("Từ chối kế hoạch", () => command(`supply-plans/${text(detail.id)}/reject`, { reason: reason.trim() }))}>Từ chối</button>
        </>}
        {manage && detail.status === "APPROVED" && <>
          <label>Mã nhà cung cấp <input value={supplierId} onChange={(event) => setSupplierId(event.target.value)} placeholder="Ví dụ: SUP-QA-W4-20261202" required /></label>
          <button type="button" disabled={busy || !supplierId.trim()} onClick={() => void act("Chuyển thành đơn mua hàng", async () => { const { resolveSupplierIdForPlan } = await import("./operations"); const supplier_id = await resolveSupplierIdForPlan(supplierId); return command(`supply-plans/${text(detail.id)}/purchase-order`, { supplier_id, expected_version: Number(detail.version) }); })}>Chuyển thành đơn mua hàng</button>
        </>}
      </div>
    </article>}</ProcurementModal>}
    {createOpen && <div className="admin-modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) setCreateOpen(false); }}><section className="admin-modal wide" role="dialog" aria-modal="true" aria-label="Tạo kế hoạch cung ứng"><header><div><h2>Tạo kế hoạch cung ứng</h2></div><button type="button" onClick={() => setCreateOpen(false)} aria-label="Đóng popup">×</button></header>
    {popupMessage && <p role="alert">{popupMessage}</p>}<form aria-label="Tạo hoặc xem trước kế hoạch cung ứng" onSubmit={(event) => void submitPlan(event)}>
      <h3>{detail?.status === "DRAFT" && manage ? "Sửa bản nháp hoặc tạo kế hoạch mới" : "Tạo kế hoạch mới"}</h3>
      <label>Kỳ bắt đầu <input name="horizon_start" type="date" required /></label>
      <label>Kỳ kết thúc <input name="horizon_end" type="date" required /></label>
      <label>Nguồn dự báo <input name="forecast_source" required maxLength={128} /></label>
      <label>Dự báo tại <input name="forecast_as_of" type="datetime-local" required /></label>
      <label>Nguồn tồn kho <input name="inventory_source" required maxLength={128} /></label>
      <label>Tồn kho tại <input name="inventory_as_of" type="datetime-local" required /></label>
      <label>Ngưỡng dữ liệu cũ (phút) <input name="stale_after_minutes" type="number" min={0} defaultValue={1440} required /></label>
      <label>Phiên bản chính sách <input name="policy_version" required maxLength={64} /></label>
      {lines.map((line, index) => <fieldset key={index}><legend>Dòng nguyên liệu {index + 1}</legend>
        {(["material_id", "forecast_quantity", "on_hand_quantity", "open_po_quantity", "safety_stock", "minimum_order_quantity", "pack_size", "lead_time_days"] as const).map((field) => <label key={field}>{{material_id:"Mã nguyên liệu",forecast_quantity:"Số lượng dự báo",on_hand_quantity:"Số lượng tồn kho",open_po_quantity:"Số lượng đang đặt mua",safety_stock:"Tồn kho an toàn",minimum_order_quantity:"Số lượng đặt tối thiểu",pack_size:"Quy cách đóng gói",lead_time_days:"Thời gian giao hàng (ngày)"}[field]} <input required={field !== "pack_size"} value={line[field]} onChange={(event) => setLines((current) => current.map((item, i) => i === index ? { ...item, [field]: event.target.value } : item))} /></label>)}
        {lines.length > 1 && <button type="button" onClick={() => setLines((current) => current.filter((_, i) => i !== index))}>Xóa dòng</button>}
      </fieldset>)}
      <button type="button" onClick={() => setLines((current) => [...current, emptyLine()])}>Thêm dòng nguyên liệu</button>
      <div className="proc-actions">
        <button type="submit" name="mode" value="preview" disabled={busy}>Xem trước</button>
        {manage && <button type="submit" name="mode" value="create" disabled={busy}>Tạo kế hoạch</button>}
        {manage && detail?.status === "DRAFT" && <button type="submit" name="mode" value="revise" disabled={busy}>Lưu phiên bản mới cho bản nháp đang xem</button>}
      </div>
    </form>
    {preview && <section aria-label="Kết quả xem trước"><h3>Kết quả xem trước — {text(preview.status)}</h3>{lineTable(previewLines)}</section>}
    </section></div>}
  </section>;
}
