"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useEmployeeSession } from "@/components/auth/employee-session-provider";
import { availableActions, formSpec, records, rowText, UUID_PATTERN, type FormSpec, type RecordData, type ResourceKind } from "./forms";
import { BusinessForm } from "./business-form";

const labels: Record<string, string> = { id: "Mã bản ghi", code: "Mã", name: "Tên", number: "Số chứng từ", status: "Trạng thái", supplier_type: "Loại nhà cung cấp", contact_name: "Liên hệ", phone: "Điện thoại", email: "Email", address: "Địa chỉ", legal_identifier: "Mã pháp lý", description: "Mô tả", base_unit: "Đơn vị cơ sở", preferred_supplier_id: "Nhà cung cấp ưu tiên", supplier_id: "Mã nhà cung cấp", supplier_name: "Nhà cung cấp", supplier_sku: "Mã hàng NCC", material_id: "Mã nguyên liệu", material_code: "Mã nguyên liệu", material_name: "Nguyên liệu", unit: "Đơn vị", unit_price_minor: "Đơn giá (đơn vị tiền nhỏ nhất)", currency: "Tiền tệ", minimum_quantity: "Số lượng tối thiểu", lead_time_days: "Thời gian cung ứng (ngày)", effective_from: "Hiệu lực từ (UTC)", effective_to: "Mốc kết thúc loại trừ (UTC)", active: "Đang hoạt động", revision: "Phiên bản", version: "Phiên bản dữ liệu", contract_number: "Số hợp đồng", scope: "Phạm vi hợp đồng", payment_terms: "Điều khoản thanh toán", total_amount_minor: "Tổng tiền (đơn vị tiền nhỏ nhất)", expected_delivery_date: "Ngày dự kiến nhận (UTC)", notes: "Ghi chú", created_by: "Người tạo", submitted_by: "Người trình", approved_by: "Người duyệt", sent_by: "Người ghi nhận gửi", supplier_response_note: "Phản hồi nhà cung cấp", rejection_reason: "Lý do từ chối", close_reason: "Lý do đóng", cancellation_reason: "Lý do hủy", created_at: "Tạo lúc (UTC)", updated_at: "Cập nhật lúc (UTC)", warehouse_code: "Kho", purchase_order_id: "Mã đơn mua hàng", purchase_order_number: "Số đơn mua hàng", received_by: "Người nhận", inspected_by: "Người kiểm nhận", inspected_at: "Kiểm nhận lúc (UTC)", goods_receipt_line_id: "Mã dòng phiếu", line_number: "Dòng", purchase_order_line_id: "Mã dòng đơn mua", quantity: "Số lượng đặt", received_quantity: "Đã nhận", accepted_quantity: "Đã chấp nhận", expected_open_quantity: "Dự kiến còn nhận", quantity_received: "Thực nhận", quantity_accepted: "Chấp nhận", quantity_rejected: "Từ chối", supplier_lot_code: "Lô nhà cung cấp", manufactured_on: "Ngày sản xuất (UTC)", expires_on: "Ngày hết hạn (UTC)", humidity_percent: "Độ ẩm (%)", inspection_notes: "Ghi chú kiểm nhận", quality_status: "Chất lượng", type: "Loại chênh lệch", expected_quantity: "Dự kiến", actual_quantity: "Thực tế", difference_quantity: "Chênh lệch", reason: "Lý do", decision: "Quyết định", resolution_note: "Ghi chú xử lý", resolved_by: "Người xử lý", resolved_at: "Xử lý lúc (UTC)" };

Object.assign(labels, { changed_by: "Người đổi phiên bản", change_reason: "Lý do đổi phiên bản", submitted_at: "Trình lúc (UTC)", approved_at: "Duyệt lúc (UTC)", rejected_by: "Người từ chối", rejected_at: "Từ chối lúc (UTC)", sent_at: "Ghi nhận gửi lúc (UTC)", supplier_responded_by: "Người ghi nhận phản hồi", supplier_responded_at: "Phản hồi lúc (UTC)", cancelled_by: "Người hủy", cancelled_at: "Hủy lúc (UTC)", closed_by: "Người đóng", closed_at: "Đóng lúc (UTC)" });

export function RecordDetails({ row }: { row: RecordData }) {
  return <dl className="proc-details">{Object.entries(row).filter(([key, value]) => labels[key] && value !== null && value !== undefined && typeof value !== "object").map(([key, value]) => <div key={key}><dt>{labels[key]}</dt><dd>{typeof value === "boolean" ? value ? "Có" : "Không" : rowText(value) || "—"}</dd></div>)}</dl>;
}

async function read(path: string, signal?: AbortSignal): Promise<RecordData> {
  const response = await fetch(`/api/admin/procurement/${path}`, { credentials: "same-origin", cache: "no-store", signal });
  let payload: unknown;
  try { payload = await response.json(); } catch { throw new Error("Phản hồi không hợp lệ. Không hiển thị dữ liệu giả."); }
  const data = payload && typeof payload === "object" && !Array.isArray(payload) ? payload as RecordData : undefined;
  if (!response.ok) throw new Error(`${data?.code === "PROCUREMENT_GATEWAY_ROUTE_NOT_CONFIGURED" ? "Cổng API chưa cấu hình đúng tuyến tới dịch vụ thu mua. Báo quản trị hệ thống kiểm tra gateway." : response.status === 401 ? "Vui lòng đăng nhập lại." : response.status === 403 ? "Thiếu quyền hoặc phạm vi phù hợp." : response.status === 404 ? "Không tìm thấy bản ghi." : "Không tải được dữ liệu."} ${data?.requestId ? `Mã yêu cầu: ${rowText(data.requestId)}` : ""}`);
  if (!data) throw new Error("Phản hồi không hợp lệ.");
  return data;
}

/** Resolve a supplier code (e.g. SUP-QA-W4-20261202) or internal UUID to the supplier id. */
export function findSupplierIdByCode(rows: RecordData[], code: string): string | undefined {
  const wanted = code.trim().toLowerCase();
  const row = rows.find((item) => rowText(item.code).trim().toLowerCase() === wanted);
  return row ? rowText(row.id) || undefined : undefined;
}

export async function resolveSupplierIdForPlan(value: string): Promise<string> {
  const trimmed = value.trim();
  if (UUID_PATTERN.test(trimmed)) return trimmed;
  for (let offset = 0; offset < 500; offset += 100) {
    const result = await read(`suppliers?limit=100&offset=${offset}`);
    const rows = records(result.items);
    const id = findSupplierIdByCode(rows, trimmed);
    if (id) return id;
    if (rows.length < 100) break;
  }
  throw new Error(`Không tìm thấy nhà cung cấp với mã “${trimmed}”. Kiểm tra lại mã trong danh sách Nhà cung cấp.`);
}

function RelatedCollection({ path, onSelect }: { path: string; onSelect: (row: RecordData) => void }) {
  const [offset, setOffset] = useState(0), [reload, setReload] = useState(0);
  const [data, setData] = useState<RecordData[]>(), [failure, setFailure] = useState("");
  const paged = /\/(?:contracts|revisions)$/u.test(path);
  useEffect(() => {
    const controller = new AbortController();
    void read(path + (paged ? `?limit=20&offset=${offset}` : ""), controller.signal).then((result) => {
      if (!Array.isArray(result.items)) throw new Error("Danh sách không hợp lệ.");
      if (!controller.signal.aborted) setData(records(result.items));
    }).catch((cause) => { if (!controller.signal.aborted) setFailure(cause instanceof Error ? cause.message : "Không tải được dữ liệu."); });
    return () => controller.abort();
  }, [path, offset, paged, reload]);
  function reset() { setData(undefined); setFailure(""); }
  return <section className="proc-card" aria-label="Danh sách liên quan">
    <button type="button" onClick={() => { reset(); setReload((value) => value + 1); }}>Tải lại danh sách</button>
    {failure ? <p role="alert">{failure}</p> : !data ? <p role="status">Đang tải…</p> : !data.length ? <p>Chưa có bản ghi.</p> : <div className="proc-record-grid">{data.map((row, index) => <article className="proc-card" key={rowText(row.id) || index}><RecordDetails row={row} /><button type="button" onClick={() => onSelect(row)}>Xem / thao tác bản ghi</button></article>)}</div>}
    {paged && <div className="proc-actions"><button type="button" disabled={offset === 0 || !data} onClick={() => { reset(); setOffset((value) => Math.max(0, value - 20)); }}>Trang trước</button><span>Trang {offset / 20 + 1}</span><button type="button" disabled={!data || data.length < 20} onClick={() => { reset(); setOffset((value) => value + 20); }}>Trang sau</button></div>}
  </section>;
}

export function ResourceOperations({ kind, row: initial, onChanged }: { kind: ResourceKind; row: RecordData; onChanged?: () => void }) {
  const { hasPermission, session } = useEmployeeSession();
  const [reference, setReference] = useState("");
  const [current, setCurrent] = useState(initial), [form, setForm] = useState<FormSpec>();
  const [related, setRelated] = useState<string>(), [selected, setSelected] = useState<{ kind: "contract" | "offer" | "revision"; row: RecordData }>();
  const [message, setMessage] = useState(""), [reading, setReading] = useState(false), [fresh, setFresh] = useState(true);
  const busy = useRef(false), alive = useRef(true);
  const request = useRef<AbortController | null>(null);
  useEffect(() => { alive.current = true; return () => { alive.current = false; request.current?.abort(); }; }, []);
  const actor = session?.employee.employeeId ?? "";
  const actions = fresh ? availableActions(kind, current, actor, hasPermission) : [];
  async function refresh() {
    if (busy.current) return false;
    busy.current = true; setReading(true); setFresh(false); setRelated(undefined); setSelected(undefined); setForm(undefined);
    request.current?.abort(); const controller = new AbortController(); request.current = controller;
    try {
      const result = await read(`${kind}/${rowText(current.id)}`, controller.signal);
      if (!alive.current || controller.signal.aborted) return false;
      setCurrent(result); setFresh(true); setMessage("");
      return true;
    } catch (cause) { if (alive.current && !controller.signal.aborted) setMessage(cause instanceof Error ? cause.message : "Không tải lại được dữ liệu."); return false; }
    finally { busy.current = false; if (alive.current) setReading(false); }
  }
  async function success(result: RecordData) {
    setReference(result.id ? rowText(result.id) : "");
    setMessage("Đã ghi nhận yêu cầu. Đang cập nhật trạng thái…");
    onChanged?.();
    const refreshed = await refresh();
    if (alive.current) setMessage(refreshed ? "Đã ghi nhận yêu cầu." : "Đã ghi nhận yêu cầu nhưng chưa tải được trạng thái mới. Hãy tải lại trang để kiểm tra trước khi gửi tiếp.");
  }
  function open(action: string, data = current) { setForm(formSpec(action, data)); setMessage(""); setReference(""); }
  async function selectRelated(data: RecordData) {
    if (related?.endsWith("/contracts")) {
      request.current?.abort(); const controller = new AbortController(); request.current = controller;
      try { const value = await read(`contracts/${rowText(data.id)}`, controller.signal); if (alive.current && !controller.signal.aborted) setSelected({ kind: "contract", row: value }); }
      catch (cause) { if (alive.current && !controller.signal.aborted) setMessage(cause instanceof Error ? cause.message : "Không tải được hợp đồng."); }
    } else setSelected({ kind: related?.endsWith("/offers") ? "offer" : "revision", row: data });
  }
  return <section className="proc-card" aria-label="Chi tiết và thao tác nghiệp vụ">
    <h2>Chi tiết & thao tác</h2><RecordDetails row={current} />
    {records(current.lines).length > 0 && <section aria-label="Dòng chứng từ"><h3>Các dòng chứng từ</h3><div className="proc-record-grid">{records(current.lines).map((line, index) => <article className="proc-card" key={rowText(line.id) || index}><RecordDetails row={line} /></article>)}</div></section>}
    <div className="proc-actions"><button type="button" disabled={reading} onClick={() => void refresh()}>{reading ? "Đang tải…" : "Tải lại bản hiện tại"}</button>
      {actions.map((action) => <button type="button" key={action} disabled={reading} onClick={() => open(action)}>{formSpec(action, current).title}</button>)}
      {fresh && kind === "contracts" && hasPermission("PROCUREMENT_MANAGE") && <button type="button" onClick={() => open("contract-create", { ...current, id: current.supplier_id })}>Tạo phiên bản hợp đồng mới</button>}
      {fresh && ["suppliers", "materials"].includes(kind) && hasPermission("PROCUREMENT_VIEW") && <button type="button" onClick={() => { setSelected(undefined); setRelated(`${kind}/${rowText(current.id)}/offers`); }}>Bảng giá</button>}
      {fresh && kind === "suppliers" && hasPermission("PROCUREMENT_MANAGE") && <button type="button" onClick={() => { setSelected(undefined); setRelated(`suppliers/${rowText(current.id)}/contracts`); }}>Hợp đồng</button>}
      {fresh && kind === "purchase-orders" && hasPermission("PROCUREMENT_VIEW") && <button type="button" onClick={() => { setSelected(undefined); setRelated(`purchase-orders/${rowText(current.id)}/revisions`); }}>Lịch sử phiên bản</button>}
    </div>
    {!fresh && <p role="alert">Dữ liệu chưa được xác nhận mới nhất. Các thao tác đã khóa cho tới khi tải lại thành công.</p>}
    {kind === "purchase-orders" && current.status === "PENDING_APPROVAL" && current.created_by === actor && <p>Người tạo đơn mua hàng không được tự duyệt hoặc tự từ chối đơn của mình.</p>}
    {kind === "goods-receipts" && <section><h3>Chênh lệch nhận hàng</h3>{!records(current.variances).length ? <p>Không có chênh lệch.</p> : records(current.variances).map((variance) => <article className="proc-card" key={rowText(variance.id)}><RecordDetails row={variance} />{fresh && hasPermission("PROCUREMENT_VARIANCE_RESOLVE") && variance.status === "OPEN" && <button type="button" onClick={() => open("variance-resolve", { ...variance, receipt_id: current.id, version: current.version })}>Xử lý chênh lệch</button>}</article>)}<p>Kiểm nhận không tự đưa hàng ra khỏi khu cách ly của kho hoặc tạo nghiệp vụ hoàn tiền.</p></section>}
    {message && <p role="status">{message}</p>}
    {reference && <details className="staff-references"><summary>Mã tra cứu kết quả</summary>{reference}</details>}
    {related && <RelatedCollection key={related} path={related} onSelect={(value) => void selectRelated(value)} />}
    {selected?.kind === "contract" && <ProcurementModal title="Chi tiết hợp đồng" onClose={() => setSelected(undefined)}><ResourceOperations key={`contract-${rowText(selected.row.id)}`} kind="contracts" row={selected.row} onChanged={() => { setRelated(undefined); setSelected(undefined); setMessage("Đã ghi nhận thao tác hợp đồng. Mở lại danh sách hợp đồng để xem trạng thái mới nhất."); }} /></ProcurementModal>}
    {selected?.kind === "offer" && <ProcurementModal title="Chi tiết bảng giá" onClose={() => setSelected(undefined)}><section className="proc-card"><h3>Phiên bản bảng giá</h3><RecordDetails row={selected.row} />{fresh && hasPermission("PROCUREMENT_MANAGE") && <button type="button" onClick={() => open("offer-status", selected.row)}>Bật / tắt bảng giá</button>}</section></ProcurementModal>}
    {selected?.kind === "revision" && <ProcurementModal title="Chi tiết phiên bản" onClose={() => setSelected(undefined)}><section className="proc-card"><h3>Bản phát hành lưu trữ — chỉ đọc</h3><RecordDetails row={selected.row} /><RecordDetails row={(selected.row.snapshot as RecordData) ?? {}} />{records((selected.row.snapshot as RecordData)?.lines).map((line, index) => <RecordDetails key={index} row={line} />)}</section></ProcurementModal>}
    {form && <ProcurementModal title={form.title} onClose={() => { setForm(undefined); void refresh(); }}><BusinessForm key={`${form.action}-${form.path}-${rowText(form.source.version ?? form.source.updated_at)}`} spec={form} onSuccess={success} onCancel={() => { setForm(undefined); void refresh(); }} /></ProcurementModal>}
  </section>;
}

export function ProcurementModal({ title, onClose, children }: { title: string; onClose: () => void; children: React.ReactNode }) {
  return <div className="admin-modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}><section className="admin-modal wide" role="dialog" aria-modal="true" aria-label={title}><header><div><h2>{title}</h2></div><button type="button" onClick={onClose} aria-label="Đóng popup">×</button></header>{children}</section></div>;
}

export function CreateOperations({ onChanged }: { onChanged: () => void }) {
  const { hasPermission, session } = useEmployeeSession();
  const [form, setForm] = useState<FormSpec>(), [message, setMessage] = useState("");
  const [reference, setReference] = useState("");
  const [targetAction, setTargetAction] = useState<"offer-create" | "contract-create">(), [supplierID, setSupplierID] = useState(""), [popupMessage, setPopupMessage] = useState("");
  const warehouseCodes = [...new Set((session?.permissionGrants ?? []).filter((g) => (g.permissionCode === "PROCUREMENT_RECEIVE" || g.permissionCode === "PROCUREMENT_VARIANCE_RESOLVE") && g.scopeType === "WAREHOUSE" && typeof g.scopeId === "string" && g.scopeId.trim()).map((g) => g.scopeId!.trim()))].sort();
  function openCreate(action: string) {
    const spec = formSpec(action);
    if (action === "receipt-create" && warehouseCodes.length > 0) {
      spec.fields = spec.fields.map((field) => field.name === "warehouse_code" ? { ...field, options: warehouseCodes, hint: `${field.hint ?? ""} Chọn kho bạn được phân quyền.`.trim() } : field);
      if (warehouseCodes.length === 1) spec.initial.warehouse_code = warehouseCodes[0];
    }
    setMessage(""); setReference(""); setTargetAction(undefined); setForm(spec);
  }
  const create = [...(hasPermission("PROCUREMENT_MANAGE") ? ["supplier-create", "material-create", "po-create"] : []), ...(hasPermission("PROCUREMENT_RECEIVE") ? ["receipt-create"] : [])];
  return <section className="proc-card" aria-label="Tạo mới nghiệp vụ"><h2>Tạo mới</h2><div className="proc-actions">{create.map((action) => <button type="button" key={action} onClick={() => openCreate(action)}>{formSpec(action).title}</button>)}
    {hasPermission("PROCUREMENT_MANAGE") && <><button type="button" onClick={() => { setForm(undefined); setMessage(""); setReference(""); setPopupMessage(""); setTargetAction("offer-create"); }}>Tạo bảng giá</button><button type="button" onClick={() => { setForm(undefined); setMessage(""); setReference(""); setPopupMessage(""); setTargetAction("contract-create"); }}>Tạo hợp đồng</button></>}
    </div>
    {!create.length && <p>Chưa có quyền tạo dữ liệu.</p>}
    {message && <p role="status">{message}</p>}
    {reference && <details className="staff-references"><summary>Mã tra cứu kết quả</summary>{reference}</details>}
    {targetAction && <ProcurementModal title={targetAction === "offer-create" ? "Tạo bảng giá" : "Tạo hợp đồng"} onClose={() => setTargetAction(undefined)}><form className="proc-actions" onSubmit={(event) => { event.preventDefault(); const action = targetAction; setPopupMessage("Đang tra nhà cung cấp…"); void resolveSupplierIdForPlan(supplierID).then((id) => { setForm(formSpec(action, { id })); setTargetAction(undefined); setPopupMessage(""); }).catch((cause) => setPopupMessage(cause instanceof Error ? cause.message : "Không tra được nhà cung cấp.")); }}><label>Mã nhà cung cấp <input required value={supplierID} onChange={(event) => setSupplierID(event.target.value)} placeholder="Ví dụ: SUP-QA-W4-20261202" /></label><small>Nhập mã nhà cung cấp như trong danh sách, ví dụ SUP-QA-W4-20261202.</small>{popupMessage && <p role="alert">{popupMessage}</p>}<button type="submit">Tiếp tục</button><button type="button" onClick={() => setTargetAction(undefined)}>Hủy</button></form></ProcurementModal>}
    {form && <ProcurementModal title="Tạo mới" onClose={() => setForm(undefined)}><BusinessForm key={form.action} spec={form} onCancel={() => setForm(undefined)} onSuccess={async (result) => { setReference(result.id ? rowText(result.id) : ""); setForm(undefined); setMessage("Đã ghi nhận yêu cầu. Kiểm tra trạng thái trước khi tiếp tục."); onChanged(); }} /></ProcurementModal>}
  </section>;
}

/** Allows direct contract lookup (MANAGE) and receipt lookup (RECEIVE), without
 * inventing a supplier/PO VIEW grant for these independent permissions. */
export function DirectLookup({ onChanged }: { onChanged: () => void }) {
  const { hasPermission, session } = useEmployeeSession();
  const options: Array<[ResourceKind, string]> = [...(hasPermission("PROCUREMENT_VIEW") ? [["suppliers", "Nhà cung cấp"], ["materials", "Nguyên liệu"], ["purchase-orders", "Đơn mua hàng"]] as Array<[ResourceKind, string]> : []), ...(hasPermission("PROCUREMENT_MANAGE") ? [["contracts", "Hợp đồng"]] as Array<[ResourceKind, string]> : []), ...(hasPermission("PROCUREMENT_RECEIVE") || hasPermission("PROCUREMENT_VIEW") || hasPermission("PROCUREMENT_VARIANCE_RESOLVE") ? [["goods-receipts", "Phiếu nhận hàng"]] as Array<[ResourceKind, string]> : [])];
  const [kind, setKind] = useState<ResourceKind>(options[0]?.[0] ?? "goods-receipts"), [id, setID] = useState("");
  const [result, setResult] = useState<{ kind: ResourceKind; row: RecordData }>(), [message, setMessage] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); request.current?.abort(); setResult(undefined);
    if (!options.some(([value]) => value === kind) || !id.trim()) { setMessage("Chọn loại bản ghi và nhập mã bản ghi."); return; }
    const controller = new AbortController(); request.current = controller; setMessage("Đang tra cứu…");
    try {
      let recordId = id.trim();
      if (!UUID_PATTERN.test(recordId)) {
        // Users know the displayed code (e.g. QA234-SUP), not the internal UUID.
        const field = kind === "purchase-orders" ? "number" : kind === "contracts" ? "contract_number" : "code";
        let found: RecordData | undefined;
        for (let offset = 0; offset < 500 && !found; offset += 100) {
          const list = await read(`${kind}?limit=100&offset=${offset}`, controller.signal);
          const rows = records(list.items);
          found = rows.find((item) => rowText(item[field]).trim().toLowerCase() === recordId.toLowerCase());
          if (rows.length < 100) break;
        }
        if (!found) throw new Error(`Không tìm thấy bản ghi với mã “${recordId}”. Kiểm tra lại mã trong danh sách.`);
        recordId = rowText(found.id);
      }
      const row = await read(`${kind}/${recordId}`, controller.signal); if (!controller.signal.aborted) { setResult({ kind, row }); setMessage(""); } }
    catch (cause) { if (!controller.signal.aborted) setMessage(cause instanceof Error ? cause.message : "Không tải được dữ liệu."); }
  }
  if (!options.length) return null;
  return <section className="proc-card" aria-label="Tìm bản ghi theo mã"><h2>Tìm bản ghi theo mã</h2><form onSubmit={(event) => void submit(event)} className="proc-actions">
    <label>Loại bản ghi <select value={kind} onChange={(event) => { request.current?.abort(); setResult(undefined); setMessage(""); setKind(event.target.value as ResourceKind); }}>{options.map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
    <label>Mã bản ghi <input required value={id} onChange={(event) => setID(event.target.value)} placeholder="Ví dụ: QA234-SUP" /></label><button className="admin-primary-button">Tìm bản ghi</button>
  </form><p>Nhập mã hiển thị trong danh sách (ví dụ QA234-SUP) hoặc mã bản ghi. Quyền xử lý chênh lệch không tự cấp quyền đọc phiếu.</p>{message && <p role="status">{message}</p>}
    {result && <ProcurementModal title="Chi tiết bản ghi" onClose={() => setResult(undefined)}><ResourceOperations key={`${result.kind}-${rowText(result.row.id)}-${rowText(result.row.updated_at)}`} kind={result.kind} row={result.row} onChanged={onChanged} /></ProcurementModal>}
  </section>;
}
