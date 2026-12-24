import { cookies } from "next/headers";
import { readAccessTokenCookie } from "@/lib/auth/access-token-cookie";
import { usesIdentityBff } from "@/lib/auth/oidc-config";
import { credentialHeaders, SESSION_COOKIE } from "@/lib/auth/server-credential";
import { closedPeriod, orderMetrics, type PeriodQuery } from "./order-period";
import styles from "./order-summary.module.css";

const ranges = [[1, "1 ngày"], [7, "7 ngày"], [30, "30 ngày"]] as const;
const dateLabel = (iso: string) => iso.split("-").reverse().join("/");

async function load(from: string, to: string) {
  const url = process.env.ANALYTICS_ADMIN_UPSTREAM_URL?.replace(/\/$/, "");
  if (!url) return null;
  const jar = await cookies();
  const credential = usesIdentityBff() ? jar.get(SESSION_COOKIE)?.value : readAccessTokenCookie(jar);
  if (!credential) return null;
  const headers = credentialHeaders(new Headers({ Accept: "application/json" }), credential);
  const result = await fetch(url + "/dashboard?" + new URLSearchParams({ from, to }), {
    cache: "no-store", redirect: "error", headers, signal: AbortSignal.timeout(6000)
  });
  // Analytics checks the active employee and ANALYTICS_DASHBOARD_VIEW at GLOBAL scope.
  if (result.status === 401 || result.status === 403) return null;
  if (!result.ok) throw new Error("Analytics unavailable");
  return orderMetrics(await result.json(), from, to);
}

export async function OrderSummary({ query }: { query: PeriodQuery }) {
  const { from, to, through, yesterday, days } = closedPeriod(query, new Date());
  const cards = await load(from, to).catch(() => undefined);
  if (cards === null) return null;
  return (
    <section className={styles.summary} aria-label="Thống kê đơn hàng">
      <div className={styles.top}>
        <div>
          <h2>Đơn hàng theo kỳ</h2>
          <p>{days > 1 && dateLabel(from) + " – "}{dateLabel(through)} · Giờ Việt Nam</p>
        </div>
        <form action="/admin" method="get">
          <label>Khoảng thời gian
            <select name="period" defaultValue={days}>
              {ranges.map(([n,label]) => <option value={n} key={n}>{label}</option>)}
            </select>
          </label>
          <label>Đến hết ngày
            <input name="through" type="date" required max={yesterday} defaultValue={through} />
          </label>
          <button type="submit">Xem báo cáo</button>
        </form>
      </div>
      {!cards ? <p role="alert">Chưa thể tải số liệu đơn hàng. Chọn “Xem báo cáo” để thử lại.</p> : <>
        <div className={styles.cards}>
          {cards.map(card => <div key={card.label}>
            <span>{card.label}</span>
            <strong>{card.value ?? "—"}</strong>
            <small data-quality={card.quality}>{card.note}</small>
          </div>)}
        </div>
        <p>Tính theo lần đầu đơn đạt từng mốc trong hệ thống Order v3. Khoản hoàn sau đó không làm giảm số đơn đã thanh toán. Đối soát COD chỉ được tính khi có mốc thanh toán.</p>
      </>}
    </section>
  );
}
