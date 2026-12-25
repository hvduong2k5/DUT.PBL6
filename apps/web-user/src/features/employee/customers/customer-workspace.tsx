"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { customerService } from "./service";
import { CUSTOMER_STATUS_LABELS, CustomerApiError, type AdminCustomer, type CustomerStatus } from "./types";

const PAGE_SIZE = 25;
const dateTime = new Intl.DateTimeFormat("vi-VN", { dateStyle: "short", timeStyle: "short" });

const GENDER_LABELS: Record<string, string> = {
  MALE: "Nam", FEMALE: "Nữ", OTHER: "Khác", UNSPECIFIED: "Chưa cập nhật"
};

function errorMessage(cause: unknown): string {
  return cause instanceof CustomerApiError ? cause.message : "Không thể tải danh sách khách hàng; vui lòng thử lại.";
}

export function CustomerWorkspace() {
  const [items, setItems] = useState<AdminCustomer[]>([]);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<CustomerStatus | "">("");
  const [applied, setApplied] = useState<{ q: string; status: CustomerStatus | "" }>({ q: "", status: "" });
  const [selected, setSelected] = useState<AdminCustomer | null>(null);
  const requestSequence = useRef(0);

  const load = useCallback(async (nextOffset: number, filters: { q: string; status: CustomerStatus | "" }) => {
    const sequence = ++requestSequence.current;
    setLoading(true);
    setError(null);
    try {
      const result = await customerService.list({ q: filters.q, status: filters.status, limit: PAGE_SIZE, offset: nextOffset });
      if (sequence !== requestSequence.current) return;
      setItems(result.items);
      setTotal(result.total);
      setOffset(result.offset);
    } catch (cause) {
      if (sequence !== requestSequence.current) return;
      setItems([]);
      setTotal(0);
      setError(errorMessage(cause));
    } finally {
      if (sequence === requestSequence.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(() => load(0, { q: "", status: "" }));
  }, [load]);

  function applyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const filters = { q: search.trim(), status };
    setApplied(filters);
    void load(0, filters);
  }

  function resetFilters() {
    setSearch("");
    setStatus("");
    const filters = { q: "", status: "" as const };
    setApplied(filters);
    void load(0, filters);
  }

  const page = Math.floor(offset / PAGE_SIZE) + 1;
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return <main className="admin-page">
    <header className="admin-page-header">
      <div>
        <nav>Kinh doanh<span>/</span>Khách hàng</nav>
        <h1>Khách hàng</h1>
        <p>Hồ sơ khách hàng đã đăng ký. Tìm theo tên, số điện thoại hoặc email; bấm vào khách hàng để xem chi tiết.</p>
      </div>
    </header>

    {error && <p className="admin-inline-error" role="alert">{error}</p>}

    <section className="admin-list-card">
      <form className="admin-list-toolbar" onSubmit={applyFilters} aria-label="Tìm kiếm khách hàng">
        <label className="admin-table-search"><span aria-hidden="true">⌕</span>
          <input aria-label="Tìm theo tên, số điện thoại hoặc email" value={search} maxLength={100} onChange={(event) => setSearch(event.target.value)} placeholder="Tìm tên, số điện thoại, email…" />
        </label>
        <select aria-label="Trạng thái khách hàng" value={status} onChange={(event) => setStatus(event.target.value as CustomerStatus | "")}>
          <option value="">Mọi trạng thái</option>
          <option value="ACTIVE">Đang hoạt động</option>
          <option value="PENDING_VERIFICATION">Chờ xác minh</option>
          <option value="SUSPENDED">Đã tạm khóa</option>
          <option value="DELETED">Đã xóa</option>
        </select>
        <button className="admin-primary-button" type="submit" disabled={loading}>Tìm kiếm</button>
        <button className="admin-filter-reset" type="button" onClick={resetFilters} disabled={loading}>Đặt lại</button>
      </form>
      <div className="admin-table-meta">
        <span>{loading ? "Đang tải…" : `${total} khách hàng`}</span>
        <span>Trang {page}/{pageCount}</span>
      </div>
      {loading ? <div className="admin-empty"><h3>Đang tải khách hàng</h3></div>
        : items.length === 0 ? <div className="admin-empty"><h3>Không có khách hàng phù hợp</h3><p>Thử đổi từ khóa hoặc trạng thái lọc.</p></div>
        : <div className="admin-table-wrap"><table className="admin-table">
          <thead><tr>
            <th>Khách hàng</th><th>Liên hệ</th><th>Giới tính</th><th>Trạng thái</th>
            <th>Ngày tạo</th><th>Cập nhật</th><th>Chi tiết</th>
          </tr></thead>
          <tbody>{items.map((customer) => <tr key={customer.id}>
            <td><strong>{customer.fullName}</strong><small>{customer.id}</small></td>
            <td>{customer.phoneNumber || "—"}<small>{customer.email || "Chưa có email"}</small></td>
            <td>{GENDER_LABELS[customer.gender] ?? customer.gender}</td>
            <td><span className="admin-status">{CUSTOMER_STATUS_LABELS[customer.status]}</span></td>
            <td>{dateTime.format(new Date(customer.createdAt))}</td>
            <td>{dateTime.format(new Date(customer.updatedAt))}</td>
            <td><button className="admin-filter-reset" type="button" onClick={() => setSelected(customer)}>Xem</button></td>
          </tr>)}</tbody>
        </table></div>}
      <footer className="admin-pagination">
        <span>{total} khách hàng</span>
        <div>
          <button type="button" aria-label="Trang trước" disabled={loading || offset === 0} onClick={() => void load(Math.max(0, offset - PAGE_SIZE), applied)}>‹</button>
          <button type="button" aria-label="Trang sau" disabled={loading || offset + PAGE_SIZE >= total} onClick={() => void load(offset + PAGE_SIZE, applied)}>›</button>
        </div>
      </footer>
    </section>

    {selected && <div className="admin-modal-backdrop">
      <section className="admin-modal" role="dialog" aria-modal="true" aria-label="Chi tiết khách hàng">
        <header>
          <div><h2>{selected.fullName}</h2><p>{CUSTOMER_STATUS_LABELS[selected.status]}</p></div>
          <button type="button" aria-label="Đóng" onClick={() => setSelected(null)}>×</button>
        </header>
        <div className="admin-action-form">
          <label>Số điện thoại<input readOnly value={selected.phoneNumber || "—"} /></label>
          <label>Email<input readOnly value={selected.email || "Chưa có email"} /></label>
          <label>Giới tính<input readOnly value={GENDER_LABELS[selected.gender] ?? selected.gender} /></label>
          <label>Mã hồ sơ<input readOnly value={selected.id} /></label>
          <label>Mã tài khoản<input readOnly value={selected.userId} /></label>
          <label>Ngày tạo<input readOnly value={dateTime.format(new Date(selected.createdAt))} /></label>
          <label>Cập nhật gần nhất<input readOnly value={dateTime.format(new Date(selected.updatedAt))} /></label>
          <footer><button className="admin-secondary-button" type="button" onClick={() => setSelected(null)}>Đóng</button></footer>
        </div>
      </section>
    </div>}
  </main>;
}
