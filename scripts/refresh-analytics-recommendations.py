"""Refresh required recommendation sources on the Docker host, then sync and build.

Uses the existing local PostgreSQL socket authentication and worker env file.
Owner queries remain repeatable-read, read-only transactions. No credentials are
copied from containers. Invoke through a systemd timer; each failed step exits 1.
"""

import argparse
import importlib.util
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
WORKER = """
import json, logging, sys
from datetime import UTC, datetime
from analytics_service.recommendation.models import Config
from analytics_service.recommendation.sources import sync_once
from analytics_service.recommendation.store import Store
logging.disable(logging.CRITICAL)
try:
    store = Store(Config.load())
    now = datetime.now(UTC)
    store.cleanup(now)
    results = sync_once(store)
    with store.connect() as conn:
        store.check_sources(store.sources(conn, baskets=False), datetime.now(UTC))
    generation = store.build(datetime.now(UTC))
    print(json.dumps({"generationId": str(generation), "imported": sum(
        r.get("status") == "IMPORTED" for r in results)}))
except Exception as exc:
    print(json.dumps({"error": getattr(exc, "code", type(exc).__name__)}))
    sys.exit(1)
"""


def docker_json(*args):
    result = subprocess.run(
        ["docker", *args], capture_output=True, text=True, timeout=30, check=False
    )
    if result.returncode:
        raise RuntimeError("Docker discovery failed")
    return json.loads(result.stdout)


def current_image(prefix):
    if not re.fullmatch(r"[a-z0-9]{24}", prefix):
        raise ValueError("Expected a Coolify application UUID")
    result = subprocess.run(
        ["docker", "ps", "-q", "--filter", f"name=^/{prefix}-"],
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    ids = result.stdout.split()
    if result.returncode or not ids:
        raise RuntimeError("Analytics API container unavailable")
    matches = [
        c
        for c in docker_json("inspect", *ids)
        if re.fullmatch(rf"/{prefix}-[0-9]+", c["Name"]) and c["State"]["Running"]
    ]
    if len(matches) != 1:
        raise RuntimeError("Expected exactly one running Analytics API container")
    # The immutable image ID remains correct if a tag moves during deployment.
    return matches[0]["Image"]


def refresh(args):
    image = current_image(args.api_prefix)
    config = args.config.resolve(strict=True)
    outbox = args.outbox.resolve(strict=True)
    worker_env = args.worker_env.resolve(strict=True)
    scope = json.loads((config / "scope.json").read_text(encoding="utf-8"))
    module_spec = importlib.util.spec_from_file_location(
        "recommendation_publisher", ROOT / "scripts/publish-analytics-recommendation.py"
    )
    publisher = importlib.util.module_from_spec(module_spec)
    module_spec.loader.exec_module(publisher)
    # Mount only the two complete snapshots we just published. A full outbox
    # scan can outlive the 120-second sellability window on long-lived hosts.
    mounts = []
    for dataset, database in (
        ("catalog", args.catalog_db),
        ("sellability", args.inventory_db),
    ):
        metadata = publisher.export(
            dataset,
            scope,
            outbox,
            psql_command=[
                "docker",
                "exec",
                "-i",
                args.postgres_container,
                "psql",
                "-U",
                args.db_user,
                "-d",
                database,
            ],
        )
        relative = Path(publisher.OWNERS[dataset]) / metadata["snapshotId"]
        mounts.extend(["-v", f"{outbox / relative}:/outbox/{relative.as_posix()}:ro"])
        print(json.dumps({"dataset": dataset, **metadata}), flush=True)
    # The optional Order publisher runs on its own 15-minute schedule.
    orders = outbox / "order-service"
    if orders.is_dir() and not orders.is_symlink():
        mounts.extend(["-v", f"{orders}:/outbox/order-service:ro"])
    result = subprocess.run(
        [
            "docker",
            "run",
            "--rm",
            "--pull=never",
            "--user",
            "root",
            "--network",
            args.network,
            "--env-file",
            str(worker_env),
            "-v",
            f"{config}:/config:ro",
            *mounts,
            "--entrypoint",
            "python",
            image,
            "-c",
            WORKER,
        ],
        capture_output=True,
        text=True,
        timeout=180,
        check=False,
    )
    # Only the worker's structured status is exposed, never Docker stderr/env.
    try:
        status = json.loads(result.stdout)
    except ValueError:
        raise RuntimeError("Recommendation worker did not return a status") from None
    if result.returncode or "error" in status or not status.get("generationId"):
        code = status.get("error", "WORKER_FAILED")
        if not isinstance(code, str) or not re.fullmatch(r"[A-Za-z0-9_]+", code):
            code = "WORKER_FAILED"
        raise RuntimeError(f"Recommendation refresh failed ({code})")
    print(json.dumps({"status": "READY", **status}), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("api-prefix", "postgres-container", "catalog-db", "inventory-db"):
        parser.add_argument("--" + flag, required=True)
    parser.add_argument("--config", type=Path, required=True)
    parser.add_argument("--outbox", type=Path, required=True)
    parser.add_argument("--worker-env", type=Path, required=True)
    parser.add_argument("--db-user", default="admin")
    parser.add_argument("--network", default="coolify")
    try:
        refresh(parser.parse_args())
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
        # Discovery/query failures can contain sensitive underlying diagnostics.
        message = str(exc) if isinstance(exc, (RuntimeError, ValueError)) else type(exc).__name__
        print(json.dumps({"status": "FAILED", "reason": message}), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
