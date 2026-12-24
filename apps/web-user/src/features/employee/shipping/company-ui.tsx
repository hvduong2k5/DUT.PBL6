import { useEffect, useState, type ReactNode } from "react";
import { publicError, tripLabel } from "./company-view";
import styles from "./company.module.css";

const paths = {
  truck:
    "M2 5h12v12H7m-4 0H2V5m12 4h4l4 5v3h-2m-6 0h2M7 18a2 2 0 1 1-4 0 2 2 0 0 1 4 0m13 0a2 2 0 1 1-4 0 2 2 0 0 1 4 0",
  box: "M3 7l9-5 9 5v10l-9 5-9-5V7Zm0 0 9 5 9-5m-9 5v10M7.5 4.5l9 5",
  search: "M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0Zm-2 6 6 6",
  reload: "M21 4v6h-6M3 20v-6h6M4 9a8.5 8.5 0 0 1 15-3l2 4M3 14l2 4a8.5 8.5 0 0 0 15-3",
  person: "M16 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM4 21v-2a6 6 0 0 1 6-6h4a6 6 0 0 1 6 6v2",
  clock: "M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2",
  arrow: "M4 12h16m-6-6 6 6-6 6",
  pin: "M20 10c0 5-8 12-8 12S4 15 4 10a8 8 0 1 1 16 0Zm-5 0a3 3 0 1 1-6 0 3 3 0 1 1 6 0",
};

export function Icon({ name }: { name: keyof typeof paths }) {
  return (
    <svg
      aria-hidden="true"
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  );
}

export function TripPage({
  title,
  driver,
  refresh,
  busy,
  children,
}: {
  title: string;
  driver?: boolean;
  refresh: () => void;
  busy: boolean;
  children: ReactNode;
}) {
  return (
    <div className={`admin-page ${styles.page}`}>
      <header className={`admin-page-header ${styles.header}`}>
        <div>
          <nav>
            {driver ? "Công việc của tôi" : "Vận hành"} <span>›</span> Giao hàng nội bộ
          </nav>
          <h1>{title}</h1>
        </div>
        <button className={styles.secondary} disabled={busy} onClick={refresh}>
          <Icon name="reload" /> Làm mới
        </button>
      </header>
      {children}
    </div>
  );
}

export function TripStatus({ status }: { status: string }) {
  const warn = ["DELIVERY_FAILED", "CANCELLED", "CREATION_FAILED"].includes(status);
  return (
    <span className={styles.badge} data-warn={warn}>
      {tripLabel(status)}
    </span>
  );
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className={styles.empty} role="status">
      <Icon name="truck" />
      <h2>{title}</h2>
      {children}
    </div>
  );
}

type Read<T> = { data: T; error?: never } | { data?: never; error: string } | { data?: never; error?: never };

// Each request lives inside a keyed selection. Old responses cannot replace a new trip.
export function useRead<T>(read: () => Promise<T>, failure: string) {
  const [state, setState] = useState<Read<T>>({});
  useEffect(() => {
    let active = true;
    void Promise.resolve().then(async () => {
      if (!active) return;
      try {
        const data = await read();
        if (active) setState({ data });
      } catch (error) {
        if (active) setState({ error: publicError(error, failure) });
      }
    });
    return () => {
      active = false;
    };
  }, [read, failure]);
  return state;
}
