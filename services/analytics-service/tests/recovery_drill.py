"""Only run inside the disposable recovery Compose project on GitHub Actions."""

import os
import sys
import time
from dataclasses import replace
from datetime import UTC, datetime
from uuid import UUID

from clickhouse_connect.driver.exceptions import ClickHouseError

from analytics_service import db, snapshots
from analytics_service.config import COHORT, Settings
from analytics_service.migrate import clickhouse

OLD, LIVE = UUID(int=101), UUID(int=102)
DAILY = snapshots.DAILY
BACKUP = "Disk('drill', 'snapshot.zip')"


def seed(settings, worker, admin):
    with db.connect(settings) as conn:
        for generation, state in ((OLD, "RETIRED"), (LIVE, "PUBLISHED")):
            count, digest = snapshots.materialize(
                worker,
                generation,
                [
                    dict(
                        cohort=COHORT,
                        order_id=generation,
                        milestone="PAID",
                        occurred_at=datetime(2026, 1, 1, tzinfo=UTC),
                        event_id=str(generation),
                    )
                ],
            )
            conn.execute(
                """INSERT INTO serving_generation
                (generation_id,scope_key,pipeline,state,created_at,published_at,fact_count,fact_digest)
                VALUES (%s,%s,%s,%s,now()-interval '2 hours',now(),%s,%s)""",
                (generation, settings.scope, settings.pipeline, state, count, digest),
            )
            conn.execute(
                "INSERT INTO generation_cutoff VALUES (%s,'synthetic','demo',0,123)", (generation,)
            )
        conn.execute("INSERT INTO serving_pointer VALUES (%s,%s,now())", (settings.scope, LIVE))
    admin.command(f"BACKUP TABLE {DAILY}, TABLE {snapshots.FACT} TO {BACKUP}")
    print("Synthetic snapshots and ClickHouse backup ready")


def verify(settings, admin, restored):
    database = "recovered" if restored else "analytics_db"
    if restored:
        settings = replace(
            settings, postgres_dsn=settings.postgres_dsn.rsplit("/", 1)[0] + "/recovered"
        )
    with db.connect(settings) as conn:
        assert conn.execute("SELECT generation_id FROM serving_pointer").fetchall() == [
            {"generation_id": LIVE}
        ]
        assert (
            conn.execute(
                "SELECT count(*) AS n FROM generation_cutoff WHERE next_offset=123"
            ).fetchone()["n"]
            == 2
        )
        rows = conn.execute(
            "SELECT generation_id,fact_digest,fact_count,purged_at,state FROM serving_generation"
        ).fetchall()
        assert {r["generation_id"] for r in rows} == {OLD, LIVE}
        for row in rows:
            generation = row["generation_id"]
            assert row["state"] == ("PUBLISHED" if generation == LIVE else "RETIRED")
            removed = not restored and generation == OLD
            assert (row["purged_at"] is not None) == removed
            facts = admin.query(f"""SELECT cohort,order_id,milestone,occurred_at,business_date,source_event_id
                FROM {database}.order_milestone_fact WHERE generation_id=toUUID('{generation}')""").result_rows
            daily = admin.query(f"""SELECT cohort,business_date,milestone,order_count FROM
                {database}.order_milestone_daily WHERE generation_id=toUUID('{generation}')""").result_rows
            if removed:
                assert not facts and not daily
            else:
                assert len(facts) == row["fact_count"] == 1
                assert snapshots.fact_checksum(facts) == row["fact_digest"]
                assert daily == [(COHORT, facts[0][4], "PAID", 1)]
    print(f"Verified {database}: pointer, cutoffs, fact digest, daily counts and purge state")


def recover(settings, worker, admin):
    admin.command("CREATE DATABASE recovered")
    admin.command(f"""RESTORE TABLE {DAILY} AS recovered.order_milestone_daily,
       TABLE {snapshots.FACT} AS recovered.order_milestone_fact FROM {BACKUP}""")
    verify(settings, admin, True)
    scope = "database='analytics_db' AND table='order_milestone_daily' AND is_done=0"

    def queue():
        return admin.query(
            f"SELECT mutation_id,command FROM system.mutations WHERE {scope} ORDER BY create_time,mutation_id"
        ).result_rows

    assert not queue()
    admin.command(f"SYSTEM STOP MERGES {DAILY}")
    try:
        # Force an ambiguous response from the actual worker. STOP MERGES
        # leaves the accepted mutation pending beyond the HTTP read timeout.
        try:
            snapshots.purge(settings, worker)
        except ClickHouseError as exc:
            if "timed out" not in str(exc).lower() and "timeout" not in str(exc).lower():
                raise
        else:
            raise AssertionError("Expected a transport timeout on the blocked DELETE")
        accepted = queue()
        assert len(accepted) == 1 and str(OLD) in accepted[0][1]
        snapshots.purge(settings, worker)
        assert queue() == accepted
        print("Timed-out DELETE accepted once and retry did not enqueue another mutation")
        # Reproduce two extra submissions by a legacy producer.
        for _ in range(2):
            admin.command(
                f"ALTER TABLE {DAILY} DELETE WHERE generation_id=toUUID('{OLD}') SETTINGS mutations_sync=0"
            )
        pending = queue()
        assert len(pending) == 3 and len({r[1] for r in pending}) == 1
        assert str(OLD) in pending[0][1] and str(LIVE) not in pending[0][1]
        for _ in range(2):
            fresh = clickhouse(settings)
            try:
                snapshots.purge(settings, fresh)
            finally:
                fresh.close()
            assert queue() == pending
        with db.connect(settings) as conn:
            assert (
                conn.execute(
                    "SELECT purged_at FROM serving_generation WHERE generation_id=%s", (OLD,)
                ).fetchone()["purged_at"]
                is None
            )
        for mid, _ in pending[1:]:
            assert mid.startswith("mutation_") and mid.endswith(".txt") and mid[9:-4].isdigit()
            statement = f"KILL MUTATION WHERE {scope} AND mutation_id='{mid}'"
            preview = admin.query(statement + " TEST")
            assert len(preview.result_rows) == 1 and mid in preview.result_rows[0]
            admin.command(statement)
        assert queue() == pending[:1]
        print("Pending duplicates 3 -> 3 after retries -> 1 after two targeted cancellations")
    finally:
        admin.command(f"SYSTEM START MERGES {DAILY}")
    for _ in range(120):
        if not queue():
            break
        time.sleep(0.25)
    assert not queue()
    # A stale candidate must be protected even if a pointer references it.
    with db.connect(settings) as conn:
        conn.execute(
            "UPDATE serving_pointer SET generation_id=%s WHERE scope_key=%s", (OLD, settings.scope)
        )
    snapshots.purge(settings, worker)
    with db.connect(settings) as conn:
        assert (
            conn.execute(
                "SELECT purged_at FROM serving_generation WHERE generation_id=%s", (OLD,)
            ).fetchone()["purged_at"]
            is None
        )
        conn.execute(
            "UPDATE serving_pointer SET generation_id=%s WHERE scope_key=%s", (LIVE, settings.scope)
        )
    with db.connect(settings) as other:
        other.execute("SELECT pg_advisory_xact_lock(hashtextextended('analytics:purge',13))")
        snapshots.purge(settings, worker)
        assert (
            other.execute(
                "SELECT purged_at FROM serving_generation WHERE generation_id=%s", (OLD,)
            ).fetchone()["purged_at"]
            is None
        )
    snapshots.purge(settings, worker)
    snapshots.purge(settings, worker)
    verify(settings, admin, False)
    verify(settings, admin, True)
    print(
        "Recovery drill PASS: zero pending daily mutations, live data preserved, retired data recoverable"
    )


if __name__ == "__main__":
    settings = Settings.load()
    if not (
        __debug__
        and os.getenv("ISOLATED_RECOVERY") == "1"
        and settings.clickhouse_host == "clickhouse"
        and settings.postgres_dsn == "postgresql://analytics_worker:local-worker@postgres/analytics"
        and settings.pipeline == "order-v3-test"
    ):
        raise SystemExit("Requires disposable test services")
    worker = clickhouse(settings)
    admin = clickhouse(
        replace(
            settings, clickhouse_user="analytics_migrator", clickhouse_password="local-migrator"
        )
    )
    try:
        {"seed": seed, "recover": recover}[sys.argv[1]](settings, worker, admin)
    finally:
        worker.close()
        admin.close()
