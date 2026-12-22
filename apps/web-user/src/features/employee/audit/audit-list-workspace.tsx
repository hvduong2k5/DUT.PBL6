"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type ReactNode } from "react";
import { AuditApiError, type AuditEntrySummary, type AuditListResult, type AuditOutcome } from "./types";
import { auditService } from "./service";
import { draftFromFilters, filtersFromSearchParams, offsetFromSearchParams, searchParamsFromDraft, type AuditFilterDraft } from "./audit-filters";

const PAGE_SIZE = 25;
const DATE_TIME = new Intl.DateTimeFormat("vi-VN", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });

function outcomeLabel(outcome: AuditOutcome | null): string {
  if (outcome === "SUCCESS") return "Thành công";
  if (outcome === "DENIED") return "Bị từ chối";
  if (outcome === "FAILED") return "Thất bại";
  return "Không xác định";
}

function formatTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : DATE_TIME.format(date);
}

function AuditState({ title, message, action }: { title: string; message: string; action?: ReactNode }) {
  return <section className="admin-empty audit-state">
    <h3>{title}</h3>
    <p>{message}</p>
    {action}
  </section>;
}

function AuditFilterForm({ initial, onApply, onReset }: { initial: AuditFilterDraft; onApply: (draft: AuditFilterDraft) => void; onReset: () => void }) {
  const [draft, setDraft] = useState<AuditFilterDraft>(initial);
  function update(key: keyof AuditFilterDraft, value: string) {
    setDraft((current) => ({ ...current, [key]: value }));
  }
  return <form className="audit-filter-grid" onSubmit={(event: FormEvent<HTMLFormElement>) => { event.preventDefault(); onApply(draft); }} aria-label="Bộ lọc nhật ký kiểm toán">
    <label>Thời gian từ<input type="datetime-local" value={draft.from} onChange={(event) => update("from", event.target.value)} /></label>
    <label>Thời gian đến<input type="datetime-local" value={draft.to} onChange={(event) => update("to", event.target.value)} /></label>
    <label>Người thực hiện<input value={draft.actor} onChange={(event) => update("actor", event.target.value)} placeholder="staff:…" maxLength={200} /></label>
    <label>Hành động<input value={draft.action} onChange={(event) => update("action", event.target.value)} placeholder="AssignTask" maxLength={200} /></label>
    <label>Kết quả<select value={draft.outcome} onChange={(event) => update("outcome", event.target.value)}><option value="">Tất cả</option><option value="SUCCESS">Thành công</option><option value="DENIED">Bị từ chối</option><option value="FAILED">Thất bại</option></select></label>
    <label>Loại đối tượng<input value={draft.entityType} onChange={(event) => update("entityType", event.target.value)} placeholder="FULFILLMENT_ORDER" maxLength={100} /></label>
    <label>Mã đối tượng<input value={draft.entityId} onChange={(event) => update("entityId", event.target.value)} placeholder="ORDER-…" maxLength={200} /></label>
    <label>Nguồn<input value={draft.source} onChange={(event) => update("source", event.target.value)} placeholder="https://…" maxLength={200} /></label>
    <label>Request ID<input value={draft.requestId} onChange={(event) => update("requestId", event.target.value)} maxLength={200} /></label>
    <div className="audit-filter-actions">
      <button className="admin-primary-button" type="submit">Lọc nhật ký</button>
      <button className="admin-filter-reset" type="button" onClick={onReset}>Đặt lại</button>
    </div>
  </form>;
}

export function AuditListWorkspace() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const filters = useMemo(() => filtersFromSearchParams(searchParams), [searchParams]);
  const offset = offsetFromSearchParams(searchParams);
  const [data, setData] = useState<AuditListResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<AuditApiError | null>(null);
  const requestSequence = useRef(0);

  const load = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setError(null);
    try {
      const result = await auditService.list(filters, PAGE_SIZE, offset);
      if (sequence !== requestSequence.current) return;
      setData(result);
    } catch (cause) {
      if (sequence !== requestSequence.current) return;
      setData(null);
      setError(cause instanceof AuditApiError ? cause : new AuditApiError(0, "AUDIT_UNAVAILABLE", "Không thể tải nhật ký kiểm toán."));
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [filters, offset]);

  useEffect(() => {
    void Promise.resolve().then(load);
  }, [load]);

  function apply(draft: AuditFilterDraft) {
    const params = searchParamsFromDraft(draft);
    router.replace(params.toString() ? `${pathname}?${params.toString()}` : pathname);
  }

  function reset() {
    router.replace(pathname);
  }

  function goToOffset(nextOffset: number) {
    const params = new URLSearchParams(searchParams.toString());
    if (nextOffset > 0) params.set("offset", String(nextOffset));
    else params.delete("offset");
    router.replace(params.toString() ? `${pathname}?${params.toString()}` : pathname);
  }

  const page = Math.floor(offset / PAGE_SIZE) + 1;
  const hasPrevious = offset > 0;

  return <div className="admin-page">
    <header className="admin-page-header">
      <div>
        <nav>Admin <span>›</span> Quản trị <span>›</span> Nhật ký kiểm toán</nav>
        <h1>Nhật ký kiểm toán</h1>
        <p>Sổ cái bất biến của các hành động nghiệp vụ. Chỉ tra cứu; mọi thao tác ghi đều bị từ chối ở tầng lưu trữ.</p>
      </div>
      <div className="admin-page-actions">
        <button className="admin-secondary-button" type="button" onClick={() => void load()} disabled={loading}>Làm mới</button>
      </div>
    </header>

    <section className="admin-list-card">
      <AuditFilterForm key={searchParams.toString()} initial={draftFromFilters(filters)} onApply={apply} onReset={reset} />
    </section>

    <section className="admin-list-card">
      {loading ? <div className="admin-page-skeleton" aria-busy="true"><div /><div /><div /></div> : null}

      {!loading && error?.status === 401 ? <AuditState title="Phiên đăng nhập đã hết hạn" message="Vui lòng đăng nhập lại bằng tài khoản nhân viên để xem nhật ký kiểm toán." action={<Link className="admin-primary-button" href="/login?returnUrl=%2Fadmin%2Faudit">Đăng nhập lại</Link>} /> : null}
      {!loading && error?.status === 403 ? <AuditState title="Không đủ quyền xem nhật ký kiểm toán" message="Cần permission AUDIT_VIEW với phạm vi GLOBAL. Grant theo kho không mở được toàn bộ nhật ký." /> : null}
      {!loading && error && error.status !== 401 && error.status !== 403 ? <AuditState title="Chưa thể tải nhật ký kiểm toán" message={error.message} action={<button className="admin-primary-button" type="button" onClick={() => void load()}>Thử lại</button>} /> : null}

      {!loading && !error && data && data.items.length === 0 ? <AuditState title="Không có bản ghi phù hợp" message="Thử nới khoảng thời gian hoặc bỏ bớt bộ lọc." /> : null}

      {!loading && !error && data && data.items.length > 0 ? <>
        <div className="admin-table-meta"><span>Hiển thị <strong>{data.items.length}</strong> bản ghi</span><span>Trang {page}</span></div>
        <div className="admin-table-wrap">
          <table className="admin-table audit-table">
            <thead><tr><th>Thời gian</th><th>Người thực hiện</th><th>Hành động</th><th>Đối tượng</th><th>Kết quả</th><th>Nguồn</th><th>Request ID</th><th aria-label="Chi tiết" /></tr></thead>
            <tbody>{data.items.map((item: AuditEntrySummary) => <tr key={item.eventId}>
              <td><span>{formatTime(item.occurredAt)}</span></td>
              <td><strong>{item.actorId}</strong>{item.actorRole ? <small>{item.actorRole}</small> : null}</td>
              <td><strong>{item.action}</strong>{item.changeReason ? <small>{item.changeReason}</small> : null}</td>
              <td><strong>{item.entityType}</strong><small>{item.entityId}</small></td>
              <td><span className={`audit-outcome audit-outcome-${(item.outcome ?? "UNKNOWN").toLowerCase()}`}>{outcomeLabel(item.outcome)}</span></td>
              <td><span className="audit-source">{item.source}</span></td>
              <td><code>{item.requestId ?? "—"}</code></td>
              <td><Link className="audit-row-link" href={`/admin/audit/${encodeURIComponent(item.eventId)}`} aria-label={`Xem chi tiết sự kiện ${item.eventId}`}>Xem</Link></td>
            </tr>)}</tbody>
          </table>
        </div>
        <footer className="admin-pagination">
          <span>Trang {page} · {data.items.length} bản ghi</span>
          <div>
            <button type="button" disabled={!hasPrevious} onClick={() => goToOffset(Math.max(0, offset - PAGE_SIZE))} aria-label="Trang trước">‹</button>
            <button type="button" className="active">{page}</button>
            <button type="button" disabled={!data.hasMore} onClick={() => goToOffset(offset + PAGE_SIZE)} aria-label="Trang sau">›</button>
          </div>
        </footer>
      </> : null}
    </section>
  </div>;
}
