import { parseCustomerIntakeCommand, parseCustomerIntakeReceipt, type CustomerIntakeCommand, type CustomerIntakeReceipt } from "./intake-create-model";
import { parseCustomerIntakeHistory } from "./intake-history-model";
import { orderIdPattern, parseOptionsJson, parseReturnOptions, type ReturnOptions } from "./options-model";

export const intakeGuardKey = "care-return-create-unresolved.v1";
export interface IntakeGuard {
  blocked(): boolean;
  matches(nonce: string): boolean;
  reserve(nonce: string): Promise<void>;
  release(nonce: string, current: () => boolean): Promise<void>;
}
export interface CreateDependencies { fetch: typeof fetch; guard: IntakeGuard; uuid(): string; now(): number }
export interface CreateSnapshot {
  phase: "idle" | "preparing" | "ready" | "sending" | "uncertain" | "committed" | "blocked";
  message: string; options?: ReturnOptions; receipt?: CustomerIntakeReceipt; retryAt?: number; retryAllowed?: boolean;
}
const initial: CreateSnapshot = { phase: "idle", message: "" };
const recovery = "Mất bản gốc hoặc có yêu cầu cần đối soát. Không tạo khóa mới; hãy tra cứu lịch sử và liên hệ hỗ trợ.";
const uncertain = "Chưa xác định kết quả. Bản gốc đã khóa trong bộ nhớ; chỉ thử lại đúng yêu cầu ban đầu hoặc liên hệ hỗ trợ.";
class ChangedCustomer extends Error {}
class CreateInputError extends Error {}

export async function readCreateJSON(response: Response, limit = 65536): Promise<string> {
  if (!response.ok) throw new Error("Không thể xác minh dữ liệu. Kiểm tra đăng nhập và thử tra cứu lại.");
  return readBoundedJSON(response, limit);
}

export async function readBoundedJSON(response: Response, limit: number): Promise<string> {
  if (!/^application\/json(?:\s*;|$)/iu.test(response.headers.get("content-type") ?? "") || !response.body) throw new Error("Không thể xác minh dữ liệu. Kiểm tra đăng nhập và thử tra cứu lại.");
  const reader = response.body.getReader(); const chunks: Uint8Array[] = []; let length = 0;
  try { while (true) { const next = await reader.read(); if (next.done) break; length += next.value.length; if (length > limit) { await reader.cancel(); throw new Error("Phản hồi vượt giới hạn."); } chunks.push(next.value); } }
  finally { reader.releaseLock(); }
  const bytes = new Uint8Array(length); let offset = 0;
  for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(bytes);
}
export async function readCreateOwner(fetcher: typeof fetch, signal: AbortSignal): Promise<string> {
  const response = await fetcher("/api/auth/me", { credentials: "include", cache: "no-store", redirect: "error", signal });
  const value = parseOptionsJson(await readCreateJSON(response)) as { authenticated?: boolean; customerAccess?: boolean; principal?: { principalType?: string; principalId?: string } };
  if (value?.authenticated !== true || value.customerAccess !== true || value.principal?.principalType !== "CUSTOMER"
    || typeof value.principal.principalId !== "string" || !orderIdPattern.test(value.principal.principalId)) throw new Error("Cần đăng nhập bằng tài khoản khách hàng hợp lệ.");
  return value.principal.principalId;
}
export function browserIntakeGuard(): IntakeGuard {
  const locked = async (operation: () => void) => {
    if (!globalThis.isSecureContext || !navigator.locks) throw new Error("Trình duyệt chưa hỗ trợ khóa an toàn. Không gửi yêu cầu; hãy liên hệ hỗ trợ.");
    await navigator.locks.request("care-return-create-guard.v1", { ifAvailable: true }, lock => { if (!lock) throw new Error(recovery); operation(); });
  };
  return {
    blocked: () => { if (!globalThis.isSecureContext || !navigator.locks) throw new Error("Safe browser storage/locks unavailable"); return localStorage.getItem(intakeGuardKey) !== null; },
    matches: nonce => localStorage.getItem(intakeGuardKey) === nonce,
    reserve: nonce => locked(() => { if (localStorage.getItem(intakeGuardKey) !== null) throw new Error(recovery); localStorage.setItem(intakeGuardKey, nonce); if (localStorage.getItem(intakeGuardKey) !== nonce) throw new Error(recovery); }),
    release: (nonce, current) => locked(() => { if (!current() || localStorage.getItem(intakeGuardKey) !== nonce) throw new Error(recovery); localStorage.removeItem(intakeGuardKey); })
  };
}

/** One mounted session, one frozen command. No persisted PII/key or automatic POST. */
export class ReturnCreateSession {
  private snapshot: CreateSnapshot = initial;
  private listeners = new Set<() => void>();
  private pending: AbortController | null = null;
  private epoch = 0;
  private alive = false;
  private busy = false;
  private owner = "";
  private envelope?: Readonly<{ body: string; key: string; nonce: string; order: string; owner: string }>;
  constructor(private deps: CreateDependencies) {}
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  getSnapshot = () => this.snapshot;
  getServerSnapshot = () => initial;
  private emit(value: CreateSnapshot) { if (this.alive) { this.snapshot = value; this.listeners.forEach(listener => listener()); } }
  mount() { this.alive = true; try { this.emit(this.deps.guard.blocked() ? { phase: "blocked", message: recovery } : initial); } catch { this.emit({ phase: "blocked", message: "Không đọc được dấu chặn trình duyệt. Không gửi yêu cầu; hãy liên hệ hỗ trợ." }); } }
  dispose() { this.alive = false; this.epoch++; this.pending?.abort(); this.pending = null; this.busy = false; this.owner = ""; this.envelope = undefined; this.snapshot = initial; }
  cancelPreparation() { if (this.envelope || this.snapshot.phase === "blocked" || this.snapshot.phase === "committed") return; this.epoch++; this.pending?.abort(); this.pending = null; this.busy = false; this.owner = ""; this.emit(initial); }
  conceal() {
    this.epoch++; this.pending?.abort(); this.pending = null; this.busy = false; this.owner = "";
    this.emit(this.envelope ? { phase: "uncertain", message: uncertain, retryAllowed: this.snapshot.retryAllowed, retryAt: this.snapshot.retryAt } : this.snapshot.phase === "committed" || this.snapshot.phase === "blocked" ? { phase: "blocked", message: "Thông tin đã ẩn. Hãy dùng tra cứu hồ sơ/hỗ trợ, không gửi yêu cầu thay thế." } : { phase: "idle", message: "Thông tin đã ẩn; tra cứu và xác minh lại phiên trước khi tiếp tục." });
  }
  observeGuard() {
    try { if (this.envelope ? !this.deps.guard.matches(this.envelope.nonce) : this.deps.guard.blocked()) this.block(); }
    catch { this.block(); }
  }
  private block() { this.epoch++; this.pending?.abort(); this.pending = null; this.busy = false; this.owner = ""; this.envelope = undefined; this.emit({ phase: "blocked", message: recovery }); }
  hasFrozen() { return !!this.envelope; }
  async evidenceOwner(signal: AbortSignal): Promise<string> {
    if (this.snapshot.phase !== "ready" || !this.owner || this.envelope) throw new Error("Tra cứu lại trước khi tải ảnh.");
    let owner: string;
    try { owner = await readCreateOwner(this.deps.fetch, signal); } catch { this.conceal(); throw new Error("Cần xác minh lại phiên trước khi tải ảnh."); }
    if (owner !== this.owner) { this.block(); throw new Error("Phiên khách hàng đã thay đổi. Thông tin đã ẩn."); }
    return owner;
  }
  async prepare(order: string) {
    if (this.envelope || this.snapshot.phase === "blocked" || this.snapshot.phase === "committed") return;
    this.cancelPreparation(); const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller; this.busy = true;
    this.emit({ phase: "preparing", message: "Đang kiểm tra phiên, lịch sử cục bộ và thông tin Order…" });
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]);
    try {
      if (!orderIdPattern.test(order)) throw new CreateInputError("Nhập mã đơn UUID chữ thường hợp lệ.");
      if (this.deps.guard.blocked()) { this.block(); return; }
      const owner = await readCreateOwner(this.deps.fetch, signal);
      const history = parseCustomerIntakeHistory(parseOptionsJson(await readCreateJSON(await this.deps.fetch(`/api/care-returns/returns/orders/${order}/intakes`, { cache: "no-store", credentials: "include", redirect: "error", signal }))), order);
      if (history.items.length || history.has_more) throw new CreateInputError("Đơn đã có intake cục bộ (kể cả đã hủy). Hãy xem hồ sơ/lịch sử và nhờ hỗ trợ, không mở yêu cầu thay thế tại đây.");
      if (this.deps.now() - Date.parse(history.observed_at) > 180000 || Date.parse(history.observed_at) > this.deps.now() + 30000) throw new Error("Lịch sử tham khảo đã cũ. Hãy tra cứu lại.");
      const options = parseReturnOptions(parseOptionsJson(await readCreateJSON(await this.deps.fetch(`/api/care-returns/returns/orders/${order}/intake-options`, { cache: "no-store", credentials: "include", redirect: "error", signal }))), order);
      if (Math.min(Date.parse(options.captured_at) + 180000, Date.parse(options.eligibility_expires_at)) <= this.deps.now() || Date.parse(options.captured_at) > this.deps.now() + 30000) throw new Error("Thông tin Order đã cũ. Hãy tra cứu lại.");
      if (await readCreateOwner(this.deps.fetch, signal) !== owner) throw new ChangedCustomer();
      if (this.alive && epoch === this.epoch) { this.owner = owner; this.emit({ phase: "ready", message: "Lịch sử chỉ là quan sát cục bộ, không chứng minh Order không có admission. Chỉ tiếp tục nếu đây thực sự là yêu cầu mới đầu tiên.", options }); }
    } catch (error) { if (this.alive && epoch === this.epoch) this.emit({ phase: "idle", message: error instanceof ChangedCustomer ? "Phiên khách hàng đã đổi. Không gửi yêu cầu; hãy xác minh lại." : error instanceof CreateInputError ? error.message : "Không thể xác minh phiên/lịch sử/Order. Không tạo yêu cầu; hãy tra cứu lại hoặc liên hệ hỗ trợ." }); }
    finally { if (epoch === this.epoch) { this.busy = false; this.pending = null; } }
  }
  async submit(input?: { resolution?: CustomerIntakeCommand["requested_resolution"]; reason: string; note: string; lines: CustomerIntakeCommand["lines"]; evidence: string[]; fresh: boolean }) {
    if (this.busy || !this.alive || this.snapshot.phase === "blocked" || this.snapshot.phase === "committed" || this.snapshot.retryAllowed === false || (this.snapshot.retryAt ?? 0) > this.deps.now()) return;
    const baseline = this.snapshot;
    const epoch = ++this.epoch; const controller = new AbortController(); this.pending = controller; this.busy = true;
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(20000)]);
    try {
      if (!this.envelope) {
        const options = this.snapshot.options;
        if (!options || !input?.fresh || !this.owner || Math.min(Date.parse(options.captured_at) + 180000, Date.parse(options.eligibility_expires_at)) <= this.deps.now()) throw new CreateInputError("Xác nhận yêu cầu mới và tra cứu Order còn mới trước khi gửi.");
        const available = new Map(options.lines.map(line => [line.order_line_id, line.order_reported_available_quantity]));
        if (input.lines.some(line => !available.has(line.order_line_id) || line.quantity > available.get(line.order_line_id)!)) throw new CreateInputError("Số lượng phải thuộc các dòng Order vừa tra cứu.");
        const body = JSON.stringify({ order_id: options.order_id, requested_resolution: input.resolution ?? "RETURN_AND_REFUND", reason_code: input.reason.trim(), customer_note: input.note.trim(), lines: input.lines, evidence_file_ids: input.evidence });
        try { parseCustomerIntakeCommand(body); if (new TextEncoder().encode(body).length > 65536) throw new Error(); } catch { throw new CreateInputError("Kiểm tra lý do, ghi chú, số lượng và tối đa 6 ảnh hợp lệ trước khi gửi."); }
        this.emit({ phase: "sending", message: "Đang khóa bản gốc và xác minh phiên trước khi gửi…" });
        let owner: string;
        try { owner = await readCreateOwner(this.deps.fetch, signal); } catch { this.conceal(); return; }
        if (owner !== this.owner) throw new ChangedCustomer();
        if (!this.alive || epoch !== this.epoch) return;
        const nonce = this.deps.uuid(); const key = this.deps.uuid();
        if (!orderIdPattern.test(nonce) || !orderIdPattern.test(key) || nonce === key) throw new CreateInputError("Không thể tạo định danh an toàn; chưa gửi yêu cầu.");
        await this.deps.guard.reserve(nonce);
        if (!this.alive || epoch !== this.epoch) return; // Marker remains: no receipt acknowledged.
        this.envelope = Object.freeze({ body, key, nonce, owner, order: options.order_id });
      }
      const original = this.envelope;
      if (!this.deps.guard.matches(original.nonce)) { this.block(); return; }
      this.emit({ phase: "sending", message: "Đang gửi đúng bản gốc; không đóng trang hoặc gửi ở tab khác." });
      if (await readCreateOwner(this.deps.fetch, signal) !== original.owner) throw new ChangedCustomer();
      if (!this.alive || epoch !== this.epoch) return;
      const response = await this.deps.fetch("/api/care-returns/returns/intakes", { method: "POST", credentials: "include", cache: "no-store", redirect: "error", headers: { "Content-Type": "application/json", "Idempotency-Key": original.key }, body: original.body, signal });
      if (response.status !== 200 && response.status !== 201) {
        const retry = response.headers.get("retry-after"); await response.body?.cancel();
        if (this.alive && epoch === this.epoch) this.emit({ phase: "uncertain", message: uncertain, retryAllowed: [401, 429, 500, 502, 503, 504].includes(response.status), ...(retry && /^[0-9]{1,6}$/u.test(retry) ? { retryAt: this.deps.now() + Number(retry) * 1000 } : {}) });
        return;
      }
      const receipt = parseCustomerIntakeReceipt(await readCreateJSON(response), original.order);
      if (await readCreateOwner(this.deps.fetch, signal) !== original.owner) throw new ChangedCustomer();
      if (!this.alive || epoch !== this.epoch) return;
      let cleared = false;
      try { await this.deps.guard.release(original.nonce, () => this.alive && epoch === this.epoch && this.envelope === original); cleared = true; } catch { /* Receipt does not authorize clearing a foreign/unreadable marker. */ }
      if (!this.alive || epoch !== this.epoch) return;
      this.envelope = undefined; this.owner = "";
      this.emit({ phase: "committed", message: "Care đã lưu hồ sơ cục bộ. Đây chưa phải chấp thuận, hoàn tiền, lấy hàng hoặc nhập lại tồn bán được." + (cleared ? "" : " Dấu chặn trình duyệt chưa được gỡ; liên hệ hỗ trợ trước yêu cầu mới."), receipt });
    } catch (error) {
      if (this.alive && epoch === this.epoch) {
        if (error instanceof ChangedCustomer) this.block();
        else if (this.envelope) this.emit({ phase: "uncertain", message: uncertain });
        else { let blocked = true; try { blocked = this.deps.guard.blocked(); } catch { /* Fail closed. */ } this.emit(blocked ? { phase: "blocked", message: recovery } : { ...baseline, message: error instanceof CreateInputError ? error.message : "Không thể chuẩn bị yêu cầu; xác minh đăng nhập và dữ liệu trước khi thử lại." }); }
      }
    } finally { if (epoch === this.epoch) { this.busy = false; this.pending = null; } }
  }
}
