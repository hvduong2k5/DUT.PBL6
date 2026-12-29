"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { AuditApiError, type AuditEntryDetail, type AuditIntegrityBroken } from "./types";
import { auditService } from "./service";
import { auditOutcomeLabel, formatAuditTime } from "./audit-display";

type IntegrityState =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "ok" }
  | { status: "broken"; result: AuditIntegrityBroken }
  | { status: "error"; message: string };

function prettyState(value: Record<string, unknown> | null): string {
  if (value === null) return "null";
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return "{}";
  }
}

function DetailField({ label, children }: { label: string; children: ReactNode }) {
  return <div><dt>{label}</dt><dd>{children}</dd></div>;
}

export function AuditDetailWorkspace({ eventId }: { eventId: string }) {
  const [item, setItem] = useState<AuditEntryDetail | null>(null);
  const [error, setError] = useState<AuditApiError | null>(null);
  const [loading, setLoading] = useState(true);
  const [integrity, setIntegrity] = useState<IntegrityState>({ status: "idle" });
  const requestSequence = useRef(0);

  const load = useCallback(async () => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setError(null);
    try {
      const result = await auditService.detail(eventId);
      if (sequence !== requestSequence.current) return;
      setItem(result);
    } catch (cause) {
      if (sequence !== requestSequence.current) return;
      setItem(null);
      setError(cause instanceof AuditApiError ? cause : new AuditApiError(0, "AUDIT_UNAVAILABLE", "Không thể tải sự kiện kiểm toán."));
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, [eventId]);

  useEffect(() => {
    void Promise.resolve().then(load);
  }, [load]);

  async function checkChain() {
    if (!item) return;
    setIntegrity({ status: "loading" });
    try {
      const result = await auditService.integrity(item.entityType, item.entityId);
      setIntegrity(result.ok ? { status: "ok" } : { status: "broken", result });
    } catch (cause) {
      setIntegrity({ status: "error", message: cause instanceof AuditApiError ? cause.message : "Không thể kiểm tra chuỗi toàn vẹn." });
    }
  }

  if (loading) return <div className="admin-page"><div className="admin-page-skeleton" aria-busy="true"><div /><div /><div /></div></div>;

  if (error) {
    const title = error.status === 401 ? "Phiên đăng nhập đã hết hạn"
      : error.status === 403 ? "Không đủ quyền xem sự kiện kiểm toán"
        : error.status === 404 ? "Không tìm thấy sự kiện kiểm toán"
          : "Chưa thể tải sự kiện kiểm toán";
    return <div className="admin-page">
      <section className="admin-error-state">
        <span>!</span>
        <h1>{title}</h1>
        <p>{error.message}</p>
        {error.status === 401
          ? <Link className="admin-primary-button" href={`/login?returnUrl=${encodeURIComponent(`/admin/audit/${eventId}`)}`}>Đăng nhập lại</Link>
          : error.status === 404
            ? <Link className="admin-primary-button" href="/admin/audit">Về danh sách nhật ký</Link>
            : <button className="admin-primary-button" type="button" onClick={() => void load()}>Thử lại</button>}
      </section>
    </div>;
  }

  if (!item) return null;

  const historyHref = `/admin/audit?entityType=${encodeURIComponent(item.entityType)}&entityId=${encodeURIComponent(item.entityId)}`;

  return <div className="admin-page">
    <header className="admin-page-header">
      <div>
        <nav>Admin <span>›</span> Quản trị <span>›</span> <Link href="/admin/audit">Nhật ký kiểm toán</Link> <span>›</span> Chi tiết</nav>
        <h1>{item.action}</h1>
        <p><code>{item.eventId}</code></p>
      </div>
      <div className="admin-page-actions">
        <Link className="admin-secondary-button" href="/admin/audit">Quay lại</Link>
        <Link className="admin-primary-button" href={historyHref}>Toàn bộ lịch sử đối tượng</Link>
      </div>
    </header>

    <section className="admin-list-card">
      <h2 className="audit-section-title">Thông tin sự kiện</h2>
      <dl className="audit-detail-grid">
        <DetailField label="Thời gian">{formatAuditTime(item.occurredAt)}</DetailField>
        <DetailField label="Ghi nhận lúc">{formatAuditTime(item.receivedAt)}</DetailField>
        <DetailField label="Người thực hiện"><strong>{item.actorId}</strong></DetailField>
        <DetailField label="Vai trò">{item.actorRole ?? "—"}</DetailField>
        <DetailField label="Kết quả"><span className={`audit-outcome audit-outcome-${(item.outcome ?? "unknown").toLowerCase()}`}>{auditOutcomeLabel(item.outcome)}</span></DetailField>
        <DetailField label="Đối tượng"><strong>{item.entityType}</strong> · {item.entityId}</DetailField>
        <DetailField label="Nguồn">{item.source}</DetailField>
        <DetailField label="Mã yêu cầu"><code>{item.requestId ?? "—"}</code></DetailField>
        <DetailField label="Số thứ tự">{item.sequence ?? "—"}</DetailField>
        <DetailField label="Địa chỉ mạng"> {item.ipAddress ?? "—"}</DetailField>
        <DetailField label="Chủ thể">{item.subject}</DetailField>
        <DetailField label="Loại sự kiện">{item.eventType} · phiên bản {item.specVersion}</DetailField>
        <DetailField label="Mã truy vết"><code>{item.traceparent ?? "—"}</code></DetailField>
        <DetailField label="Lý do thay đổi">{item.changeReason ?? "—"}</DetailField>
      </dl>
    </section>

    <div className="audit-two-col">
      <section className="admin-list-card">
        <h2 className="audit-section-title">Trạng thái trước</h2>
        <pre className="audit-json">{prettyState(item.beforeState)}</pre>
      </section>
      <section className="admin-list-card">
        <h2 className="audit-section-title">Trạng thái sau</h2>
        <pre className="audit-json">{prettyState(item.afterState)}</pre>
      </section>
    </div>

    <section className="admin-list-card">
      <h2 className="audit-section-title">Chuỗi hash của đối tượng</h2>
      <dl className="audit-detail-grid">
        <DetailField label="Dấu kiểm tra trước"><code className="audit-hash">{item.prevEntityHash ?? "—"}</code></DetailField>
        <DetailField label="Dấu kiểm tra hiện tại"><code className="audit-hash">{item.currentEntityHash ?? "—"}</code></DetailField>
      </dl>
      <div className="audit-integrity">
        <button className="admin-primary-button" type="button" onClick={() => void checkChain()} disabled={integrity.status === "loading"}>
          {integrity.status === "loading" ? "Đang kiểm tra…" : "Kiểm tra chuỗi"}
        </button>
        {integrity.status === "ok" ? <span className="audit-integrity-ok">✓ Chuỗi toàn vẹn: OK</span> : null}
        {integrity.status === "broken" ? <div className="audit-integrity-broken">
          <strong>Chuỗi bị đứt tại vị trí {integrity.result.brokenAtSequence}</strong>
          <span>Hash trước mong đợi: <code>{integrity.result.expectedPrevHash ?? "—"}</code></span>
          <span>Hash trước thực tế: <code>{integrity.result.actualPrevHash ?? "—"}</code></span>
        </div> : null}
        {integrity.status === "error" ? <span className="admin-inline-error">{integrity.message}</span> : null}
      </div>
    </section>
  </div>;
}
