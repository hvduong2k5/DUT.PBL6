"""Measure a single disposable Web fixture. Export counts and timings only."""
import json
import time
from collections import Counter
from math import ceil
from uuid import UUID


class PlacementProbe:
    def __init__(self, port, password, output):
        import psycopg

        self.db = psycopg.connect(
            host="127.0.0.1", port=port, dbname="web_identity", user="peer",
            password=password, connect_timeout=3, autocommit=True,
            options="-c default_transaction_read_only=on -c statement_timeout=1500",
        )
        self.file = output
        self.seen = {}
        self.orders = set()
        self.rows = []

    def observe(self, start, key, method, http, body):
        if not key or http not in (201, 202):
            raise RuntimeError(f"checkout refused: HTTP {http}")
        op = UUID(body["operation_id"])
        deadline = start + 15
        while True:
            row = self.db.execute("""
                SELECT c.status,c.order_id,c.planned_order_id,o.id,o.method,o.owner_kind,
                     (SELECT count(*) FROM orders.idempotency_records i
                        WHERE i.operation_id=c.id AND i.kind='CHECKOUT')
                FROM orders.checkout_operations c
                LEFT JOIN orders.orders o ON o.operation_id=c.id
                WHERE c.id=%s
            """, (op,)).fetchone()
            now = time.monotonic()
            if not row or row[0] in ("FAILED", "MANUAL_REVIEW") or now > deadline:
                raise RuntimeError("checkout missing, failed, manual or timed out")
            if row[0] == "SUCCEEDED":
                break
            time.sleep(0.025)
        _, result, planned, order, payment, owner, records = row
        if not order or result != order or planned != order or method != payment or records != 1:
            raise RuntimeError("inconsistent checkout, order or idempotency ledger")
        if body.get("order_id") and UUID(body["order_id"]) != order:
            raise RuntimeError("HTTP order differs from committed order")
        retry = key in self.seen
        if retry:
            if self.seen[key] != (op, order):
                raise RuntimeError("replay diverged")
        else:
            if order in self.orders:
                raise RuntimeError("two independent purchases returned the same order")
            self.seen[key] = (op, order)
            self.orders.add(order)
        self.rows.append(dict(owner=owner, method=method, replay=retry,
                              visible_ms=round((now-start)*1000, 3)))
        self.file.write_text(json.dumps({"samples": self.rows}, indent=2))

    def finish(self):
        self.db.close()
        expected = Counter({("GUEST","COD"):1, ("GUEST","VIETQR"):1,
                            ("CUSTOMER","COD"):1, ("CUSTOMER","VIETQR"):2})
        for replay in (False, True):
            if Counter((r["owner"], r["method"]) for r in self.rows if r["replay"] == replay) != expected:
                raise RuntimeError("missing placement or replay by payment and owner")
        if len(self.seen) != 5 or len(self.orders) != 5 or len(self.rows) != 10:
            raise RuntimeError("expected exactly five orders from ten POSTs")
        elapsed = sorted(r["visible_ms"] for r in self.rows if not r["replay"])
        p95 = elapsed[ceil(0.95*len(elapsed))-1]
        summary = dict(samples=self.rows, unique_orders=len(self.orders),
                       placement_p95_ms=p95, within_2s=p95 <= 2000,
                       scope="HTTP start through visible committed order, 25ms observation interval, excluding TEST settlement")
        self.file.write_text(json.dumps(summary, indent=2))
        print("Placement p95 (ms)", p95, "five orders and five replays verified", flush=True)
        if p95 > 2000:
            raise RuntimeError("placement p95 above 2s")
