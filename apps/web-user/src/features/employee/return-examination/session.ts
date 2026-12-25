import { uuid } from "../return-goods/model";
import type { InspectionGuard } from "../care-returns/inspection-session";
import { readInspectionJson } from "../care-returns/inspection-model";
import { bindExamination, parseExaminationContext, parseExamination, prepareExaminationCommand, type ExaminationCommand, type ExaminationContext, type Examination, type ExaminationCounts } from "./model";

export const examinationGuardKey = "return-examination-unresolved.v1";
const recovery = "Có dấu lệnh chưa đối soát hoặc mất bản gốc. Chỉ tra cứu; không tạo khóa mới hay xóa dấu chặn.";
const uncertain = "Chưa rõ kết quả kiểm nhận. Giữ trang này; tra cứu hoặc gửi lại đúng lệnh gốc. Không đổi nhân viên/khóa/số lượng/lý do.";
export interface ExaminationState {
  phase: "idle" | "loading" | "ready" | "sending" | "uncertain" | "recorded" | "blocked";
  message: string; context?: ExaminationContext; examination?: Examination; retryAt?: number; retryAllowed?: boolean;
}
interface Original { context: ExaminationContext; command: ExaminationCommand; owner: string; key: string; nonce: string; body: string }
interface Dependencies { fetch: typeof fetch; guard: InspectionGuard; uuid(): string; now(): number }
const initial: ExaminationState = { phase: "idle", message: "" };
export function browserExaminationGuard(): InspectionGuard {
  const locked = async (operation: () => void) => {
    if (!globalThis.isSecureContext || !navigator.locks) throw new Error(recovery);
    await navigator.locks.request(examinationGuardKey, { ifAvailable: true }, lock => { if (!lock) throw new Error(recovery); operation(); });
  };
  return {
    blocked: () => { if (!globalThis.isSecureContext || !navigator.locks) throw new Error(recovery); return localStorage.getItem(examinationGuardKey) !== null; },
    matches: nonce => localStorage.getItem(examinationGuardKey) === nonce,
    reserve: nonce => locked(() => { if (localStorage.getItem(examinationGuardKey) !== null) throw new Error(recovery); localStorage.setItem(examinationGuardKey, nonce); if (localStorage.getItem(examinationGuardKey) !== nonce) throw new Error(recovery); }),
    release: (nonce, current) => locked(() => { if (!current() || localStorage.getItem(examinationGuardKey) !== nonce) throw new Error(recovery); localStorage.removeItem(examinationGuardKey); }),
  };
}
export class ExaminationSession {
  private snapshot = initial; private listeners = new Set<() => void>(); private original?: Original;
  private alive = false; private busy = false; private epoch = 0; private loadedAt = 0; private pending?: AbortController; private recoveryBlocked = false;
  constructor(private deps: Dependencies, private owner: string) {}
  subscribe = (fn: () => void) => { this.listeners.add(fn); return () => this.listeners.delete(fn); };
  getSnapshot = () => this.snapshot;
  getServerSnapshot = () => initial;
  private emit(s: ExaminationState) { if (this.alive) { this.snapshot = s; this.listeners.forEach(fn => fn()); } }
  private blocked() { try { return this.recoveryBlocked || this.deps.guard.blocked(); } catch { return true; } }
  hasOriginal() { return !!this.original; }
  mount() { this.alive = true; this.recoveryBlocked ||= this.blocked(); this.emit(this.blocked() ? { phase: "blocked", message: recovery } : initial); }
  dispose() { this.alive = false; this.epoch++; this.pending?.abort(); this.pending = undefined; this.busy = false; this.original = undefined; this.snapshot = initial; }
  conceal() {
    this.epoch++; this.pending?.abort(); this.pending = undefined; this.busy = false;
    this.emit(this.original ? { phase: "uncertain", message: uncertain, retryAt: this.snapshot.retryAt, retryAllowed: this.snapshot.retryAllowed } : this.blocked() ? { phase: "blocked", message: recovery } : initial);
  }
  observeGuard() {
    try { if (this.original ? this.deps.guard.matches(this.original.nonce) : !this.blocked()) return; } catch { /* Fail closed. */ }
    this.epoch++; this.pending?.abort(); this.busy = false; this.original = undefined; this.recoveryBlocked = true; this.emit({ phase: "blocked", message: recovery });
  }
  private async actor(signal: AbortSignal, receive = false) {
    const response = await this.deps.fetch("/api/admin/session", { credentials: "include", cache: "no-store", redirect: "error", signal });
    if (!response.ok) { await response.body?.cancel(); throw new Error("Employee unavailable"); }
    const raw = await readInspectionJson(response, 65536) as { authenticated?: boolean; employee?: { employeeId?: string }; permissions?: unknown };
    if (raw?.authenticated !== true || raw.employee?.employeeId !== this.owner || !uuid(this.owner) || !Array.isArray(raw.permissions)
      || !raw.permissions.includes("RETURN_GOODS_INSPECTION_VIEW") || receive && !raw.permissions.includes("RETURN_GOODS_INSPECT")) throw new Error("Employee changed or denied");
  }
  private retry(response: Response) {
    const value = response.headers.get("retry-after");
    return value && /^[0-9]{1,6}$/u.test(value) ? this.deps.now() + Number(value) * 1000 : undefined;
  }
  async lookup(input: string) {
    if (!this.alive || this.busy || (this.snapshot.retryAt ?? 0) > this.deps.now()) return;
    const original = this.original; const id = original?.context.registration.request_id ?? input.trim();
    if (!uuid(id)) { this.emit({ phase: this.snapshot.phase, message: "Mã đăng ký kiểm nhận chưa đúng định dạng. Hãy dán lại đúng mã trên đăng ký kiểm nhận." }); return; }
    const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller; this.busy = true;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]);
    this.emit({ phase: "loading", message: "Đang xác minh phiên và tra cứu…", retryAllowed: this.snapshot.retryAllowed });
    try {
      await this.actor(signal);
      const response = await this.deps.fetch(`/api/admin/return-goods/requests/${id}/examination`, { credentials: "include", cache: "no-store", redirect: "error", signal });
      if (!response.ok) {
        const retryAt = this.retry(response); await response.body?.cancel();
        if (this.alive && epoch === this.epoch) this.emit({ phase: original ? "uncertain" : this.blocked() ? "blocked" : "idle", message: "Chưa đọc được đăng ký/quyền kho hoặc tính năng chưa bật. Không tạo lệnh từ 404/lỗi.", retryAt, retryAllowed: this.snapshot.retryAllowed });
        return;
      }
      if (response.status !== 200) { await response.body?.cancel(); throw new Error("Invalid status"); }
      const context = parseExaminationContext(await readInspectionJson(response, 32768), id);
      if (original) {
        if (context.warehouse_id !== original.context.warehouse_id || (Object.keys(original.context.registration) as Array<keyof ExaminationContext["registration"]>).some(k => context.registration[k] !== original.context.registration[k])
          || context.approved_lines.length !== original.context.approved_lines.length || context.approved_lines.some(l => !original.context.approved_lines.some(a => a.case_line_id === l.case_line_id && a.order_line_id === l.order_line_id && a.sku === l.sku && a.approved_quantity === l.approved_quantity))) throw new Error("Changed context");
        if (context.goods_receipt.receipt_id !== original.context.goods_receipt.receipt_id
          || context.goods_receipt.received_by !== original.context.goods_receipt.received_by
          || context.goods_receipt.received_at !== original.context.goods_receipt.received_at
          || context.goods_receipt.lines.length !== original.context.goods_receipt.lines.length
          || context.goods_receipt.lines.some(l => !original.context.goods_receipt.lines.some(a => a.case_line_id === l.case_line_id && a.received_quantity === l.received_quantity))) throw new Error("Changed custody");
        if (context.examination) bindExamination(context.examination, original.context, original.command, original.owner);
      }
      await this.actor(signal);
      if (!this.alive || epoch !== this.epoch) return;
      this.loadedAt = this.deps.now();
      // A read cannot prove the private reason/original key. Keep original until exact POST acknowledgement.
      this.emit({ phase: original ? "uncertain" : context.examination ? "recorded" : this.blocked() ? "blocked" : "ready", context, examination: context.examination ?? undefined,
        retryAllowed: this.snapshot.retryAllowed, message: original ? "Đã tra cứu; vẫn giữ lệnh gốc. Cần phản hồi gửi lại chính xác để xác nhận khóa/lý do gốc, hoặc đối soát thủ công." : context.examination ? "Đã có kết quả kiểm nhận bất biến; không gửi lệnh mới. Chờ xử lý hàng." : this.blocked() ? recovery : "Đăng ký đã xác minh; chưa có kết quả kiểm nhận tại lần đọc này. Phân loại thực tế mọi dòng và xác nhận trước khi gửi." });
    } catch {
      if (this.alive && epoch === this.epoch) this.emit({ phase: original ? "uncertain" : this.blocked() ? "blocked" : "idle", message: original ? uncertain : "Không xác minh được phiên/phạm vi/kết quả kiểm nhận. Không tạo lệnh kiểm nhận.", retryAllowed: this.snapshot.retryAllowed });
    } finally { if (epoch === this.epoch) { this.busy = false; this.pending = undefined; } }
  }
  async submit(counts: ExaminationCounts = {}, reason = "", confirmed = false) {
    if (!this.alive || this.busy || (this.snapshot.retryAt ?? 0) > this.deps.now() || ["blocked", "recorded"].includes(this.snapshot.phase) || this.original && this.snapshot.retryAllowed === false) return;
    const context = this.snapshot.context; let command: ExaminationCommand | undefined;
    if (!this.original) {
      if (!context || this.snapshot.phase !== "ready" || !confirmed || this.deps.now() - this.loadedAt > 180000 || this.blocked()) {
        this.emit({ phase: "idle", message: "Tra cứu lại, kiểm đếm và xác nhận chưa từng gửi lệnh, không có lệnh mất bản gốc cần đối soát." }); return;
      }
      try { command = prepareExaminationCommand(context, counts, reason); }
      catch (e) { this.emit({ ...this.snapshot, message: e instanceof Error ? e.message : "Số lượng/lý do chưa hợp lệ." }); return; }
    }
    const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller; this.busy = true;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]);
    this.emit({ phase: "sending", message: "Đang gửi; không rời trang…" });
    try {
      await this.actor(signal, true); if (!this.alive || epoch !== this.epoch) return;
      if (!this.original) {
        const nonce = this.deps.uuid(), key = this.deps.uuid();
        if (!uuid(nonce) || !uuid(key) || nonce === key) throw new Error("Invalid key");
        await this.deps.guard.reserve(nonce); if (!this.alive || epoch !== this.epoch) return;
        this.original = { context: structuredClone(context!), command: structuredClone(command!), owner: this.owner, nonce, key, body: JSON.stringify(command) };
      }
      const original = this.original;
      if (!this.deps.guard.matches(original.nonce)) throw new Error("Lost guard");
      await this.actor(signal, true); if (!this.alive || epoch !== this.epoch) return;
      const response = await this.deps.fetch(`/api/admin/return-goods/requests/${original.context.registration.request_id}/examination`, { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": original.key }, body: original.body, credentials: "include", cache: "no-store", redirect: "error", signal });
      if (!this.alive || epoch !== this.epoch) { await response.body?.cancel(); return; }
      if (!response.ok) {
        const retryAt = this.retry(response); await response.body?.cancel();
        this.emit({ phase: "uncertain", message: response.status === 409 ? "Xung đột lệnh/phạm vi; chỉ tra cứu và đối soát, không tạo khóa mới." : uncertain, retryAt, retryAllowed: [401, 429, 500, 502, 503, 504].includes(response.status) }); return;
      }
      if (![200, 201].includes(response.status)) { await response.body?.cancel(); throw new Error("Invalid status"); }
      const examination = bindExamination(parseExamination(await readInspectionJson(response, 32768), original.context.registration.request_id), original.context, original.command, original.owner);
      await this.actor(signal); if (!this.alive || epoch !== this.epoch) return;
      await this.deps.guard.release(original.nonce, () => this.alive && epoch === this.epoch && this.original === original);
      if (!this.alive || epoch !== this.epoch) return;
      this.original = undefined; this.emit({ phase: "recorded", context: original.context, examination, message: "Đã kiểm nhận tại kho — chờ xử lý hàng. Chưa nhập tồn bán được hoặc hoàn tiền." });
    } catch {
      if (this.alive && epoch === this.epoch) this.emit({ phase: this.original ? "uncertain" : this.blocked() ? "blocked" : "idle", message: this.original ? uncertain : recovery, retryAllowed: true });
    } finally { if (epoch === this.epoch) { this.busy = false; this.pending = undefined; } }
  }
}


