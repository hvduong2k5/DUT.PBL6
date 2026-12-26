import os
from datetime import date
from types import SimpleNamespace
from unittest.mock import MagicMock
from uuid import uuid4

import pytest

from analytics_service import __main__, snapshots
from analytics_service.config import COHORT, Settings
from analytics_service.migrate import clickhouse


def test_timeout_reuses_query_id_and_skips_already_purged_table():
    client = MagicMock()
    present = SimpleNamespace(result_rows=[(1,)])
    empty = SimpleNamespace(result_rows=[])
    client.query.side_effect = [
        empty,
        present,
        empty,
        empty,
        present,
        empty,
        empty,
        empty,
        present,
        empty,
        empty,
        empty,
        empty,
        empty,
    ]
    client.command.side_effect = [None, TimeoutError, None]
    generation = uuid4()
    with pytest.raises(TimeoutError):
        snapshots.purge_generation(client, generation)
    snapshots.purge_generation(client, generation)
    snapshots.purge_generation(client, generation)
    daily, fact, retry = client.command.call_args_list
    assert daily.kwargs["settings"]["query_id"] != fact.kwargs["settings"]["query_id"]
    assert fact == retry
    assert str(generation) in fact.kwargs["settings"]["query_id"]
    assert all(
        c.kwargs["parameters"] == {"generation": generation}
        for c in client.query.call_args_list
        if "system.mutations" not in c.args[0]
    )


@pytest.mark.parametrize(("interval", "wait"), [(60, 60), (1, 30)])
def test_builder_failure_respects_cooldown(monkeypatch, interval, wait):
    stop = MagicMock()
    stop.is_set.side_effect = [False, True]
    monkeypatch.setattr(__main__, "Event", lambda: stop)
    monkeypatch.setattr(__main__.signal, "signal", MagicMock())
    monkeypatch.setattr(__main__, "start_http_server", MagicMock())
    monkeypatch.setattr(snapshots, "build_once", MagicMock(side_effect=TimeoutError))
    __main__.worker(SimpleNamespace(build_interval=interval), "builder")
    stop.wait.assert_called_once_with(wait)


@pytest.mark.integration
@pytest.mark.skipif(
    os.getenv("RUN_ANALYTICS_INTEGRATION") != "1", reason="Requires Compose test stack"
)
def test_real_purge_repeated_on_isolated_generation():
    generation = uuid4()
    client = clickhouse(Settings.load())
    try:
        client.insert(
            snapshots.DAILY,
            [(generation, COHORT, date(2026, 1, 1), "PAID", 1)],
            column_names=["generation_id", "cohort", "business_date", "milestone", "order_count"],
            settings={"async_insert": 0},
        )
        snapshots.purge_generation(client, generation)
        snapshots.purge_generation(client, generation)
        assert not client.query(
            f"SELECT 1 FROM {snapshots.DAILY} WHERE generation_id={{generation:UUID}} LIMIT 1",
            parameters={"generation": generation},
        ).result_rows
    finally:
        client.close()


def test_unknown_queue_is_not_an_empty_queue():
    client = MagicMock()
    client.query.side_effect = TimeoutError
    with pytest.raises(TimeoutError):
        snapshots.purge_generation(client, uuid4())
    client.command.assert_not_called()


def test_success_response_with_remaining_rows_defers_purge():
    client = MagicMock()
    client.query.side_effect = [SimpleNamespace(result_rows=rows) for rows in ([], [(1,)], [(1,)])]
    assert snapshots.purge_generation(client, uuid4()) is False
    client.command.assert_called_once()
