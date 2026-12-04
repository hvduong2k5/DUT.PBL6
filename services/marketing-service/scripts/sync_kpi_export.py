"""Import KPI snapshots from normalized exports or a source API."""

import argparse
import csv
from contextlib import closing
from datetime import date
import hashlib
from http.client import HTTPException
import io
import json
import os
import re
import sqlite3
import sys
import time
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from uuid import UUID
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from normalize_kpi_export import MAX_INTEGER, TARGET_HEADER, integer

MAX_CSV_BYTES = 8192
MAX_RESPONSE_BYTES = 65536
KEY_PATTERN = re.compile(r"[A-Za-z0-9._:-]{1,160}")


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def gateway(value):
    url = urlsplit(value)
    if (url.scheme not in ("https", "http") or not url.hostname or url.username or url.password
            or url.path not in ("", "/") or url.query or url.fragment):
        raise argparse.ArgumentTypeError("Gateway must be an HTTPS origin or an HTTP loopback origin")
    if url.scheme == "http" and url.hostname not in ("127.0.0.1", "::1", "localhost"):
        raise argparse.ArgumentTypeError("HTTP is only supported on loopback")
    return value.rstrip("/")


def read_batch(path):
    with path.open("rb") as handle:
        payload = handle.read(MAX_CSV_BYTES + 1)
    return parse_batch(payload)


def parse_batch(payload):
    if len(payload) > MAX_CSV_BYTES:
        raise ValueError("Normalized CSV exceeds 8192 bytes")
    rows = list(csv.reader(io.StringIO(payload.decode("utf-8-sig")), strict=True))
    if not 2 <= len(rows) <= 32 or rows[0] != TARGET_HEADER:
        raise ValueError("Expected a normalized CSV with 1 to 31 daily rows")
    key = rows[1][0] if rows[1] else ""
    if not KEY_PATTERN.fullmatch(key) or any(len(row) != 5 or row[0] != key for row in rows[1:]):
        raise ValueError("Expected exactly one valid external execution key")
    versions = {integer(row[2], 1) for row in rows[1:]}
    if len(versions) != 1:
        raise ValueError("Expected one source version per export batch")
    expected = [
        {"date": row[1], "status": "REPORTED", "sourceVersion": integer(row[2], 1),
         "impressions": integer(row[3], 0), "clicks": integer(row[4], 0)}
        for row in rows[1:]
    ]
    return payload, key, versions.pop(), expected


def source_endpoint(value):
    url = urlsplit(value)
    if not url.path or url.query or url.fragment:
        raise argparse.ArgumentTypeError("Source API must be an absolute endpoint without a query or fragment")
    gateway(f"{url.scheme}://{url.netloc}")
    return value


def source_number(value, minimum):
    if type(value) is not int or not minimum <= value <= MAX_INTEGER:
        raise ValueError("Source API contains an invalid number")
    return value


def fetch_source(endpoint, timezone):
    # The source request carries no Marketing credentials and never follows redirects.
    request = Request(endpoint, headers={"Accept": "application/json"})
    try:
        with build_opener(NoRedirect()).open(request, timeout=15) as response:
            if response.status != 200:
                raise ValueError(f"Unexpected source API HTTP {response.status}")
            body = response.read(MAX_RESPONSE_BYTES + 1)
    except HTTPError as error:
        with error:
            raise ValueError(f"Source API HTTP {error.code}") from None
    except (OSError, HTTPException):
        raise ValueError("Source API is unavailable") from None
    if len(body) > MAX_RESPONSE_BYTES:
        raise ValueError("Source API response exceeded size limit")
    snapshot = json.loads(body)
    if not isinstance(snapshot, dict) or snapshot.get("timeZone") != timezone:
        raise ValueError("Source API time zone must match the execution time zone")
    key = snapshot.get("externalExecutionKey")
    if not isinstance(key, str) or not KEY_PATTERN.fullmatch(key):
        raise ValueError("Source API external execution key is invalid")
    version = source_number(snapshot.get("sourceVersion"), 1)
    items = snapshot.get("items")
    if not isinstance(items, list) or not 1 <= len(items) <= 31:
        raise ValueError("Source API must return 1 to 31 daily rows")
    daily_rows = {}
    for item in items:
        day = item.get("date") if isinstance(item, dict) else None
        if not isinstance(day, str) or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}", day):
            raise ValueError("Source API date must be YYYY-MM-DD")
        date.fromisoformat(day)
        if day in daily_rows:
            raise ValueError("Source API contains duplicate dates")
        daily_rows[day] = [key, day, version, source_number(item.get("impressions"), 0),
                           source_number(item.get("clicks"), 0)]
    csv_output = io.StringIO(newline="")
    writer = csv.writer(csv_output, lineterminator="\n")
    writer.writerow(TARGET_HEADER)
    writer.writerows(daily_rows[day] for day in sorted(daily_rows))
    return parse_batch(csv_output.getvalue().encode("utf-8"))


def call(opener, url, token, payload=None):
    headers = {"Authorization": f"Bearer {token}", "Accept": "application/json"}
    if payload is not None:
        headers["Content-Type"] = "text/csv; charset=utf-8"
    for attempt in range(3):
        request = Request(url, data=payload, headers=headers, method="GET" if payload is None else "PUT")
        try:
            with opener.open(request, timeout=15) as response:
                if response.status != 200:
                    raise ValueError(f"Unexpected gateway HTTP {response.status}")
                body = response.read(MAX_RESPONSE_BYTES + 1)
                if len(body) > MAX_RESPONSE_BYTES:
                    raise ValueError("Gateway response exceeded size limit")
                return json.loads(body)
        except HTTPError as error:
            with error:
                if error.code not in (502, 503, 504) or attempt == 2:
                    code = ""
                    try:
                        value = json.loads(error.read(MAX_RESPONSE_BYTES)).get("code", "")
                        if isinstance(value, str) and re.fullmatch(r"[A-Z][A-Z0-9_]{0,63}", value):
                            code = f" ({value})"
                    except (AttributeError, ValueError):
                        pass
                    raise ValueError(f"Gateway HTTP {error.code}{code}") from None
        except (URLError, TimeoutError, ConnectionError, HTTPException):
            if attempt == 2:
                raise ValueError("Gateway transport retry limit reached") from None
        time.sleep(2 ** attempt)


def sync(checkpoint, path, token, payload, key, version, expected):
    digest = hashlib.sha256(payload).hexdigest()
    failure = None
    status = "IMPORTED"
    with closing(sqlite3.connect(checkpoint, timeout=5)) as db, db:
        db.execute("""
            CREATE TABLE IF NOT EXISTS kpi_batches (
                destination TEXT NOT NULL,
                version INTEGER NOT NULL,
                sha256 TEXT NOT NULL,
                status TEXT NOT NULL CHECK (status IN ('IMPORTED', 'FAILED')),
                error TEXT,
                updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
                PRIMARY KEY (destination, version)
            )
            """)
        db.execute("BEGIN IMMEDIATE")
        previous = db.execute(
            "SELECT sha256, status FROM kpi_batches WHERE destination = ? AND version = ?",
            (path, version),
        ).fetchone()
        if previous and previous[0] != digest:
            raise ValueError("Checkpoint already has a different payload for this version")
        if previous and previous[1] == "IMPORTED":
            return "ALREADY_IMPORTED", digest
        latest = db.execute(
            "SELECT max(version) FROM kpi_batches WHERE destination = ? AND status = 'IMPORTED'",
            (path,),
        ).fetchone()[0]
        if latest is not None and version < latest:
            raise ValueError("Export version precedes the last imported version")
        try:
            opener = build_opener(NoRedirect())
            source = call(opener, path + "/source", token)
            if not isinstance(source, dict) or source.get("type") != "CSV" or source.get("externalExecutionKey") != key:
                raise ValueError("Execution is not bound to this CSV key")
            receipt = call(opener, path + "/csv", token, payload)
            if receipt != expected:
                raise ValueError("Import receipt did not match the submitted snapshots")
        except (OSError, ValueError) as error:
            failure = error
            status = "FAILED"
        db.execute("""
            INSERT INTO kpi_batches (destination, version, sha256, status, error)
            VALUES (?, ?, ?, ?, ?)
            ON CONFLICT (destination, version) DO UPDATE SET
                status = excluded.status, error = excluded.error, updated_at = CURRENT_TIMESTAMP
            """, (path, version, digest, status, str(failure) if failure else None))
    if failure:
        raise failure
    return status, digest


def read_inbox(directory):
    batches = {}
    execution_key = None
    for file in sorted(directory.iterdir()):
        if file.suffix != ".csv" or not file.is_file():
            continue
        try:
            batch = read_batch(file)
            payload, key, version, _ = batch
            if execution_key is not None and key != execution_key:
                raise ValueError("Inbox must contain exports for one execution key")
            execution_key = key
            if version in batches and batches[version][0] != payload:
                raise ValueError(f"Inbox contains different payloads for version {version}")
            batches[version] = batch
        except (OSError, ValueError, csv.Error) as error:
            raise ValueError(f"{file.name}: {error}") from error
    return [batches[version] for version in sorted(batches)]


def import_batches(args, path, token):
    if args.source_api:
        batches = [fetch_source(args.source_api, args.execution_timezone)]
    elif args.inbox is not None:
        batches = read_inbox(args.inbox)
    else:
        batches = [read_batch(args.csv)]
    for payload, key, version, expected in batches:
        try:
            status, digest = sync(args.checkpoint, path, token, payload, key, version, expected)
        except (OSError, ValueError, sqlite3.Error) as error:
            raise ValueError(f"Export version {version}: {error}") from error
        print(json.dumps({
            "status": status,
            "executionId": str(args.execution),
            "sourceVersion": version,
            "sha256": digest,
            "days": len(expected),
        }), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    input_mode = parser.add_mutually_exclusive_group(required=True)
    input_mode.add_argument("csv", type=Path, nargs="?")
    input_mode.add_argument("--inbox", type=Path, help="Directory of normalized CSVs for this execution")
    input_mode.add_argument("--source-api", type=source_endpoint, help="GET endpoint serving one KPI snapshot")
    parser.add_argument("--execution-timezone", help="IANA time zone of the execution for source API mode")
    parser.add_argument("--poll-seconds", type=int, help="Repeat source API sync at this interval")
    parser.add_argument("--gateway", required=True, type=gateway)
    parser.add_argument("--checkpoint", required=True, type=Path)
    for field in ("campaign", "revision", "execution"):
        parser.add_argument(f"--{field}", required=True, type=UUID)
    args = parser.parse_args()
    if args.source_api:
        if not args.execution_timezone:
            parser.error("Source API mode requires --execution-timezone")
        try:
            ZoneInfo(args.execution_timezone)
        except (ZoneInfoNotFoundError, ValueError):
            parser.error("Execution time zone must exist in the IANA data available to Python")
    elif args.execution_timezone or args.poll_seconds is not None:
        parser.error("--execution-timezone and --poll-seconds require --source-api")
    if args.poll_seconds is not None and args.poll_seconds < 1:
        parser.error("Poll interval must be at least one second")
    token = os.getenv("MARKETING_KPI_BEARER_TOKEN", "")
    if not re.fullmatch(r"[A-Za-z0-9._~-]{1,8192}", token):
        parser.exit(2, "Set MARKETING_KPI_BEARER_TOKEN to a valid staff bearer token\n")
    path = (
        f"{args.gateway}/api/v1/admin/marketing/campaigns/{args.campaign}/revisions/{args.revision}"
        f"/executions/{args.execution}/metrics"
    )
    while True:
        try:
            import_batches(args, path, token)
        except (OSError, ValueError, csv.Error) as error:
            message = f"KPI sync failed: {error}"
            if args.poll_seconds is None:
                parser.exit(2, message + "\n")
            print(message, file=sys.stderr, flush=True)
        if args.poll_seconds is None:
            return
        time.sleep(args.poll_seconds)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        raise SystemExit(130) from None
