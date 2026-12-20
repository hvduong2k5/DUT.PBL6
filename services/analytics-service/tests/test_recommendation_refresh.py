import importlib.util
import json
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import Mock

import pytest

ROOT = Path(__file__).resolve().parents[1]
if not (ROOT / "scripts").exists():
    ROOT = Path(__file__).resolve().parents[3]


def load_script(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / "scripts" / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@pytest.fixture
def runner():
    return load_script("refresh-analytics-recommendations")


def test_image_tracks_running_container_and_rejects_ambiguous_deploy(runner, monkeypatch):
    prefix = "a" * 24
    monkeypatch.setattr(
        runner.subprocess,
        "run",
        Mock(return_value=SimpleNamespace(returncode=0, stdout="container1\n")),
    )
    containers = [{"Name": f"/{prefix}-123", "State": {"Running": True}, "Image": "sha256:current"}]
    monkeypatch.setattr(runner, "docker_json", lambda *args: containers)
    assert runner.current_image(prefix) == "sha256:current"
    containers.append({**containers[0], "Name": f"/{prefix}-456"})
    with pytest.raises(RuntimeError, match="exactly one"):
        runner.current_image(prefix)


def test_missing_runtime_fails_before_publishing(runner, monkeypatch, tmp_path):
    monkeypatch.setattr(
        runner.subprocess, "run", Mock(return_value=SimpleNamespace(returncode=0, stdout=""))
    )
    with pytest.raises(RuntimeError, match="container unavailable"):
        runner.refresh(SimpleNamespace(api_prefix="a" * 24))
    assert not list(tmp_path.iterdir())


@pytest.mark.parametrize(
    "worker_status,returncode,ready",
    [
        ({"generationId": "generation", "imported": 2}, 0, True),
        ({"error": "RECOMMENDATION_SOURCE_UNAVAILABLE"}, 1, False),
        ({"generationId": "generation"}, 1, False),
        ({"imported": 0}, 0, False),
    ],
)
def test_ready_requires_both_exports_and_successful_build(
    runner, monkeypatch, tmp_path, capsys, worker_status, returncode, ready
):
    (tmp_path / "scope.json").write_text('{"scopeId":"test"}')
    (tmp_path / "worker.env").touch()
    args = SimpleNamespace(
        api_prefix="a" * 24,
        config=tmp_path,
        outbox=tmp_path,
        worker_env=tmp_path / "worker.env",
        catalog_db="catalog",
        inventory_db="inventory",
        postgres_container="postgres",
        db_user="reader",
        network="coolify",
    )
    monkeypatch.setattr(runner, "current_image", lambda prefix: "sha256:current")
    (tmp_path / "order-service").mkdir()
    publisher = SimpleNamespace(
        OWNERS={"catalog": "catalog-service", "sellability": "inventory-service"},
        export=Mock(return_value={"revision": 1, "snapshotId": "latest"}),
    )
    monkeypatch.setattr(runner.importlib.util, "module_from_spec", lambda spec: publisher)
    monkeypatch.setattr(
        runner.importlib.util,
        "spec_from_file_location",
        lambda *args: SimpleNamespace(loader=SimpleNamespace(exec_module=lambda module: None)),
    )
    run = Mock(
        return_value=SimpleNamespace(returncode=returncode, stdout=json.dumps(worker_status))
    )
    monkeypatch.setattr(runner.subprocess, "run", run)
    if ready:
        runner.refresh(args)
    else:
        with pytest.raises(RuntimeError):
            runner.refresh(args)
    calls = publisher.export.call_args_list
    assert [call.args[0] for call in calls] == ["catalog", "sellability"]
    assert [call.kwargs["psql_command"][-1] for call in calls] == ["catalog", "inventory"]
    command = run.call_args.args[0]
    assert f"{tmp_path}:/outbox:ro" not in command
    for owner in ("catalog-service", "inventory-service"):
        assert f"{tmp_path / owner / 'latest'}:/outbox/{owner}/latest:ro" in command
    assert f"{tmp_path / 'order-service'}:/outbox/order-service:ro" in command
    assert "sha256:current" in command and "--pull=never" in command
    assert ('"status": "READY"' in capsys.readouterr().out) is ready


def test_owner_query_failure_prevents_worker_and_success_log(runner, monkeypatch, tmp_path, capsys):
    (tmp_path / "scope.json").write_text("{}")
    (tmp_path / "worker.env").touch()
    args = SimpleNamespace(
        api_prefix="a" * 24,
        config=tmp_path,
        outbox=tmp_path,
        worker_env=tmp_path / "worker.env",
        catalog_db="catalog",
        inventory_db="inventory",
        postgres_container="postgres",
        db_user="reader",
    )
    monkeypatch.setattr(runner, "current_image", lambda prefix: "sha256:current")
    publisher = SimpleNamespace(export=Mock(side_effect=ValueError("Owner export query failed")))
    monkeypatch.setattr(runner.importlib.util, "module_from_spec", lambda spec: publisher)
    monkeypatch.setattr(
        runner.importlib.util,
        "spec_from_file_location",
        lambda *args: SimpleNamespace(loader=SimpleNamespace(exec_module=lambda module: None)),
    )
    run = Mock()
    monkeypatch.setattr(runner.subprocess, "run", run)
    with pytest.raises(ValueError, match="Owner export"):
        runner.refresh(args)
    run.assert_not_called()
    assert "READY" not in capsys.readouterr().out


def test_docker_psql_transport_preserves_read_only_snapshot_transaction(monkeypatch, tmp_path):
    publisher = load_script("publish-analytics-recommendation")
    run = Mock(
        return_value=SimpleNamespace(
            returncode=0,
            stdout=json.dumps(
                {
                    "sourceAsOf": "2026-12-14T12:00:00+00:00",
                    "window": None,
                    "violations": 0,
                    "records": [],
                }
            ),
        )
    )
    monkeypatch.setattr(publisher.subprocess, "run", run)
    scope = {
        "scopeId": "test",
        "warehouseId": "a1111111-1111-1111-1111-111111111111",
        "channel": "D2C_WEB",
        "orderCohort": "order-core-1",
    }
    transport = ["docker", "exec", "-i", "postgres", "psql", "-U", "reader", "-d", "catalog"]
    result = publisher.export("catalog", scope, tmp_path, psql_command=transport)
    assert run.call_args.args[0][: len(transport)] == transport
    statement = run.call_args.kwargs["input"]
    assert statement.startswith("BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;")
    assert statement.endswith("COMMIT;\n")
    manifest = json.loads(
        (tmp_path / "catalog-service" / result["snapshotId"] / "manifest.json").read_text()
    )
    assert manifest["recordCount"] == 0 and manifest["sourceRevision"] == 1


def test_order_timer_uses_read_only_owner_export(tmp_path, monkeypatch):
    publisher = load_script("publish-analytics-recommendation")
    scope = tmp_path / "scope.json"
    scope.write_text(
        json.dumps(
            {
                "scopeId": "test",
                "channel": "D2C_WEB",
                "orderCohort": "order-core-1",
                "warehouseId": "10000000-0000-4000-8000-000000000001",
                "identityMappingVersion": "identity-core-v1",
            }
        )
    )
    args = ["publish", "completed_baskets", str(scope), str(tmp_path)]
    monkeypatch.setattr(publisher.sys, "argv", args + ["--database", "orders"])
    with pytest.raises(SystemExit):
        publisher.main()
    monkeypatch.setattr(
        publisher.sys,
        "argv",
        args
        + [
            "--postgres-container",
            "postgres",
            "--database",
            "orders",
            "--db-user",
            "reader",
        ],
    )
    captured = {"sourceAsOf": "2026-01-01T00:00:00Z", "window": {}, "violations": 0, "records": []}
    run = Mock(return_value=SimpleNamespace(returncode=0, stdout=json.dumps(captured)))
    monkeypatch.setattr(publisher.subprocess, "run", run)
    publisher.main()
    assert run.call_args.args[0][:9] == [
        "docker",
        "exec",
        "-i",
        "postgres",
        "psql",
        "-U",
        "reader",
        "-d",
        "orders",
    ]
    statement = run.call_args.kwargs["input"]
    assert "REPEATABLE READ READ ONLY" in statement and "m.kind='COMPLETED'" in statement
    assert len(list((tmp_path / "order-service").glob("*/manifest.json"))) == 1
