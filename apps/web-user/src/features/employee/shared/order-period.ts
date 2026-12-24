export type PeriodQuery = Record<string, string | string[] | undefined>;

function shift(day: string, delta: number) {
  const t = new Date(day + "T00:00:00Z");
  t.setUTCDate(t.getUTCDate() + delta);
  return t.toISOString().slice(0, 10);
}

export function closedPeriod(query: PeriodQuery, now: Date) {
  const today = new Intl.DateTimeFormat("sv-SE", { timeZone: "Asia/Ho_Chi_Minh" }).format(now);
  const yesterday = shift(today, -1);
  const days = query.period === "1" ? 1 : query.period === "30" ? 30 : 7;
  const day = query.through;
  const through = typeof day === "string" && /^20\d{2}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/.test(day)
    && day <= yesterday && shift(day, 0) === day ? day : yesterday;
  return { days, yesterday, through, from: shift(through, 1 - days), to: shift(through, 1) };
}

const notes = {
  FRESH: "Đã đối soát",
  PARTIAL: "Thiếu ngày · Chỉ tính phần đã đối soát",
  STALE: "Dữ liệu cập nhật trễ",
  UNAVAILABLE: "Chưa có dữ liệu đối soát"
};
function record(v: unknown): v is Record<string, unknown> {
  return !!v && typeof v === "object" && !Array.isArray(v);
}

export function orderMetrics(payload: unknown, from: string, to: string) {
  if (!record(payload) || payload.from !== from || payload.to !== to || !Array.isArray(payload.metrics)) {
    throw new Error("Invalid dashboard period");
  }
  const metrics: unknown[] = payload.metrics;
  return [["orders_paid","Đơn đã thanh toán"], ["orders_completed","Đơn đã hoàn tất"]].map(([id,label]) => {
    const card = metrics.find(m => record(m) && m.metricId === id);
    if (!record(card) || typeof card.quality !== "string" || !Object.hasOwn(notes, card.quality)) {
      throw new Error("Invalid metric quality");
    }
    const quality = card.quality as keyof typeof notes;
    const value = quality === "UNAVAILABLE" ? null : card.value;
    if (quality !== "UNAVAILABLE" && (typeof value !== "string" || !/^\d+$/.test(value))) {
      throw new Error("Invalid order count");
    }
    return { label, quality, note: notes[quality], value: typeof value === "string" ? value : null };
  });
}
