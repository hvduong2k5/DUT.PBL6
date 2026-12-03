import { caseIdPattern } from "./model";
import { inspectionScope, parseInspectionReceipt, readInspectionJson, type InspectionReceipt, type InspectionScope } from "./inspection-model";

export const inspectionGuardKey = "care-inspection-unresolved.v1";
export interface InspectionGuard {
  blocked(): boolean; matches(nonce: string): boolean; reserve(nonce: string): Promise<void>;
  release(nonce: string, current: () => boolean): Promise<void>;
}
interface Dependencies { fetch: typeof fetch; guard: InspectionGuard; uuid(): string; now(): number }
interface Frozen { scope: InspectionScope; owner: string; key: string; body: string; nonce: string }
export interface InspectionState {
  phase: "idle" | "loading" | "ready" | "sending" | "uncertain" | "registered" | "blocked";
  message: string; scope?: InspectionScope; receipt?: InspectionReceipt; retryAt?: number; retryAllowed?: boolean;
}
const initial: InspectionState = { phase: "idle", message: "" };
const recovery = "Mất bản gốc hoặc có yêu cầu ở tab khác. Chỉ tra cứu; không tạo khóa mới. Liên hệ đối soát trước khi tiếp tục.";
const uncertain = "Chưa rõ kết quả. Giữ trang này; chỉ tra cứu hoặc gửi lại đúng yêu cầu gốc, không đổi hồ sơ hay khóa.";
function message(status: number) {
  if (status === 401) return "Cần đăng nhập lại; không thay thế yêu cầu gốc.";
  if (status === 403) return "Không đủ quyền hoặc phiên nhân viên đã thay đổi; giữ nguyên yêu cầu gốc.";
  if (status === 404) return "Không thấy đăng ký hoặc tính năng chưa bật. Đây không chứng minh chưa từng gửi yêu cầu.";
  if (status === 409) return "Xung đột phạm vi/khóa. Cần đối soát; không tạo khóa mới để vượt lỗi.";
  if (status === 429) return "Đang giới hạn yêu cầu. Chờ rồi tra cứu hoặc thử lại đúng bản gốc.";
  return uncertain;
}
export function browserInspectionGuard(): InspectionGuard {
  const locked = async (operation: () => void) => {
    if (!globalThis.isSecureContext || !navigator.locks) throw new Error(recovery);
    await navigator.locks.request(inspectionGuardKey, { ifAvailable: true }, lock => { if (!lock) throw new Error(recovery); operation(); });
  };
  return {
    blocked: () => { if (!globalThis.isSecureContext || !navigator.locks) throw new Error(recovery); return localStorage.getItem(inspectionGuardKey) !== null; },
    matches: nonce => localStorage.getItem(inspectionGuardKey) === nonce,
    reserve: nonce => locked(() => { if (localStorage.getItem(inspectionGuardKey) !== null) throw new Error(recovery); localStorage.setItem(inspectionGuardKey, nonce); if (localStorage.getItem(inspectionGuardKey) !== nonce) throw new Error(recovery); }),
    release: (nonce, current) => locked(() => { if (!current() || localStorage.getItem(inspectionGuardKey) !== nonce) throw new Error(recovery); localStorage.removeItem(inspectionGuardKey); }),
  };
}
export class InspectionSession {
  private snapshot = initial; private listeners = new Set<() => void>(); private frozen?: Frozen;
  private alive = false; private busy = false; private epoch = 0; private owner = ""; private loadedAt = 0;
  private pending?: AbortController;
  constructor(private deps: Dependencies) {}
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => this.listeners.delete(listener); };
  getSnapshot = () => this.snapshot;
  getServerSnapshot = () => initial;
  private emit(value: InspectionState) { if (this.alive) { this.snapshot = value; this.listeners.forEach(listener => listener()); } }
  private blocked() { try { return this.deps.guard.blocked(); } catch { return true; } }
  mount() { this.alive = true; this.emit(this.blocked() ? { phase: "blocked", message: recovery } : initial); }
  dispose() { this.alive = false; this.epoch++; this.pending?.abort(); this.pending = undefined; this.busy = false; this.owner = ""; this.frozen = undefined; this.snapshot = initial; }
  hasFrozen() { return !!this.frozen; }
  observeGuard() {
    try { if (this.frozen ? this.deps.guard.matches(this.frozen.nonce) : !this.blocked()) return; } catch { /* Fail closed. */ }
    this.epoch++; this.pending?.abort(); this.busy = false; this.frozen = undefined; this.owner = ""; this.emit({ phase: "blocked", message: recovery });
  }
  conceal() {
    this.epoch++; this.pending?.abort(); this.pending = undefined; this.busy = false; this.owner = "";
    this.emit(this.frozen ? { phase: "uncertain", message: uncertain, retryAt: this.snapshot.retryAt, retryAllowed: this.snapshot.retryAllowed } : this.blocked() ? { phase: "blocked", message: recovery } : initial);
  }
  private async actor(signal: AbortSignal, review = false) {
    const response = await this.deps.fetch("/api/admin/session", { credentials: "include", cache: "no-store", redirect: "error", signal });
    if (!response.ok) { await response.body?.cancel(); throw new Error("Employee session unavailable"); }
    const raw = await readInspectionJson(response, 65536) as { authenticated?: boolean; employee?: { employeeId?: string }; permissions?: unknown };
    if (raw?.authenticated !== true || !caseIdPattern.test(raw.employee?.employeeId ?? "") || !Array.isArray(raw.permissions)
      || !raw.permissions.includes("RETURN_CASE_VIEW") || review && !raw.permissions.includes("RETURN_CASE_REVIEW")) throw new Error("Employee session denied");
    return raw.employee!.employeeId!;
  }
  private retry(response: Response) {
    const value = response.headers.get("retry-after");
    return value && /^[0-9]{1,6}$/u.test(value) ? this.deps.now() + Number(value) * 1000 : undefined;
  }
  private async acknowledge(receipt: InspectionReceipt, original: Frozen, epoch: number) {
    await this.deps.guard.release(original.nonce, () => this.alive && epoch === this.epoch && this.frozen === original);
    if (this.alive && epoch === this.epoch) { this.frozen = undefined; this.owner = ""; this.emit({ phase: "registered", receipt, message: "Đã đăng ký kiểm nhận. Chưa xác nhận hàng về kho, kiểm xong, nhập tồn hay hoàn tiền." }); }
  }
  async lookup(input: string) {
    if (!this.alive || this.busy || (this.snapshot.retryAt ?? 0) > this.deps.now()) return;
    const original = this.frozen; const id = original?.scope.id ?? input.trim();
    if (!caseIdPattern.test(id)) { this.emit({ phase: this.snapshot.phase, message: "Nhập UUID hồ sơ Return hợp lệ." }); return; }
    const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller; this.busy = true;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]);
    this.emit({ phase: "loading", message: "Đang xác minh phiên và tra cứu…", retryAllowed: this.snapshot.retryAllowed });
    try {
      const owner = await this.actor(signal);
      if (original && owner !== original.owner) { this.observeGuard(); throw new Error("Changed employee"); }
      let scope = original?.scope;
      if (!scope) {
        const detail = await this.deps.fetch(`/api/admin/care-returns/cases/${id}`, { cache: "no-store", credentials: "include", redirect: "error", signal });
        if (!detail.ok) { await detail.body?.cancel(); throw new Error("Case unavailable"); }
        scope = inspectionScope(await readInspectionJson(detail, 1 << 20), id);
      }
      const response = await this.deps.fetch(`/api/admin/care-returns/cases/${id}/inspection-request`, { cache: "no-store", credentials: "include", redirect: "error", signal });
      if (await this.actor(signal) !== owner) throw new Error("Changed employee");
      if (!this.alive || epoch !== this.epoch) return;
      if (!response.ok) {
        const status = response.status; const retryAt = this.retry(response); await response.body?.cancel();
        if (status === 404 && !original && !this.blocked()) {
          this.owner = owner; this.loadedAt = this.deps.now(); this.emit({ phase: "ready", scope, message: message(status) });
        } else this.emit({ phase: original ? "uncertain" : this.blocked() ? "blocked" : "idle", message: message(status), retryAt, retryAllowed: this.snapshot.retryAllowed });
        return;
      }
      if (response.status !== 200) { await response.body?.cancel(); throw new Error("Invalid read status"); }
      const receipt = parseInspectionReceipt(await readInspectionJson(response), id, scope.decision, scope);
      if (await this.actor(signal) !== owner) throw new Error("Changed employee");
      if (!this.alive || epoch !== this.epoch) return;
      if (original) await this.acknowledge(receipt, original, epoch);
      else this.emit({ phase: this.blocked() ? "blocked" : "registered", receipt, message: this.blocked() ? recovery : "Đã có đăng ký; không gửi lệnh mới." });
    } catch {
      if (this.alive && epoch === this.epoch) this.emit({ phase: original ? "uncertain" : this.blocked() ? "blocked" : "idle", message: original ? uncertain : "Không xác minh được phiên/phạm vi hoặc biên nhận. Không tạo đăng ký mới.", retryAllowed: this.snapshot.retryAllowed });
    } finally { if (epoch === this.epoch) { this.busy = false; this.pending = undefined; } }
  }
  async submit(confirmed = false) {
    if (!this.alive || this.busy || (this.snapshot.retryAt ?? 0) > this.deps.now() || this.snapshot.phase === "blocked" || this.snapshot.phase === "registered") return;
    if (this.frozen && this.snapshot.retryAllowed === false) return;
    const scope = this.snapshot.scope;
    if (!this.frozen && (!confirmed || !scope || this.snapshot.phase !== "ready" || this.deps.now() - this.loadedAt > 180000 || this.blocked())) {
      this.emit({ phase: this.blocked() ? "blocked" : "idle", message: "Tra cứu lại và xác nhận chưa từng gửi/mất bản gốc trước khi đăng ký." }); return;
    }
    this.busy = true; const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]);
    this.emit({ phase: "sending", message: "Đang gửi; không đóng trang…" });
    try {
      const owner = await this.actor(signal, true);
      if (!this.alive || epoch !== this.epoch) return;
      if (!this.frozen) {
        if (owner !== this.owner) throw new Error("Changed employee");
        const nonce = this.deps.uuid(); const key = this.deps.uuid();
        if (!caseIdPattern.test(nonce) || !caseIdPattern.test(key) || nonce === key) throw new Error("Invalid identity");
        await this.deps.guard.reserve(nonce);
        if (!this.alive || epoch !== this.epoch) return;
        this.frozen = Object.freeze({ scope: Object.freeze({ ...scope! }), owner, key, nonce, body: JSON.stringify({ decision_id: scope!.decision }) });
      }
      const original = this.frozen;
      if (original.owner !== owner || !this.deps.guard.matches(original.nonce)) throw new Error("Changed employee/guard");
      if (await this.actor(signal, true) !== original.owner) throw new Error("Changed employee");
      if (!this.alive || epoch !== this.epoch) return;
      const response = await this.deps.fetch(`/api/admin/care-returns/cases/${original.scope.id}/inspection-request`, { method: "POST", headers: { "Content-Type": "application/json", "Idempotency-Key": original.key }, body: original.body, credentials: "include", cache: "no-store", redirect: "error", signal });
      if (!this.alive || epoch !== this.epoch) { await response.body?.cancel(); return; }
      if (!response.ok) {
        const retryAt = this.retry(response); await response.body?.cancel();
        this.emit({ phase: "uncertain", message: message(response.status), retryAt, retryAllowed: [401, 429, 500, 502, 503, 504].includes(response.status) }); return;
      }
      if (response.status !== 200 && response.status !== 201) { await response.body?.cancel(); throw new Error("Invalid registration status"); }
      const receipt = parseInspectionReceipt(await readInspectionJson(response), original.scope.id, original.scope.decision, original.scope);
      if (await this.actor(signal) !== original.owner) throw new Error("Changed employee");
      if (!this.alive || epoch !== this.epoch) return;
      await this.acknowledge(receipt, original, epoch);
    } catch {
      if (this.alive && epoch === this.epoch) this.emit({ phase: this.frozen ? "uncertain" : this.blocked() ? "blocked" : "idle", message: this.frozen ? uncertain : "Không thể xác minh phiên hoặc giữ bản gốc an toàn. Tra cứu/đối soát trước khi tiếp tục.", retryAllowed: true });
    } finally { if (epoch === this.epoch) { this.busy = false; this.pending = undefined; } }
  }
}
