"""Validate an actual disposable-PG outbox event, not a separately maintained example."""
import copy
import json
import os
from pathlib import Path
import subprocess

from jsonschema import Draft7Validator, Draft202012Validator, FormatChecker
import yaml

root = Path(__file__).resolve().parents[1]
if not os.environ.get("INVENTORY_TEST_DB_URL"):
    raise SystemExit("Requires a disposable INVENTORY_TEST_DB_URL; never use a live database")
schema = json.loads((root / "packages/events/schemas/inventory/v1/return_examination_recorded.event.json").read_text(encoding="utf-8"))
Draft7Validator.check_schema(schema)
run = subprocess.run(
    ["go", "test", "-json", "-count=1", "-timeout=120s", "-run", "^(TestExaminationAtomicJournalReplayAndNoStockOrFinancialEffects|TestExaminationHTTPRetainedReadLostAckReplayAndNoStockEffects)$", "./internal/returninspection"],
    cwd=root / "services/inventory-service", capture_output=True, text=True, timeout=180, check=True,
)
events = []
# test2json can split one long log line across Output records; reassemble first.
output_text = "".join(json.loads(line).get("Output", "") for line in run.stdout.splitlines())
for output in output_text.splitlines():
    if "EXAMINATION_CONTRACT=" in output:
        events.append(json.loads(output.partition("EXAMINATION_CONTRACT=")[2]))
assert len(events) == 1, "The SQL-backed producer test must emit exactly one retained event"
validator = Draft7Validator(schema, format_checker=FormatChecker())
event = events[0]
validator.validate(event)
consumer_env = dict(os.environ, CARE_EXAMINATION_CONTRACT_JSON=json.dumps(event))
subprocess.run(
    ["go", "test", "-count=1", "-run", "^TestInventoryExaminationProducerContract$", "./internal/inspection"],
    cwd=root / "services/care-service", env=consumer_env, timeout=180, check=True,
)
print("PASS: Care consumer decodes the actual retained Inventory event")
for field, value in [("disposition", "RESTOCKABLE"), ("status", "REFUND_ELIGIBLE"), ("reason", "private"), ("inspected_by", event["id"]), ("scope_hash", "bad")]:
    bad = copy.deepcopy(event)
    bad["data"][field] = value
    assert not validator.is_valid(bad), field
for value in [-1, 2147483648, None, 1.5]:
    bad = copy.deepcopy(event)
    bad["data"]["lines"][0]["intact_quantity"] = value
    assert not validator.is_valid(bad), value
for value in ["00-" + "0" * 32 + "-" + "1" * 16 + "-01", "bad"]:
    bad = copy.deepcopy(event)
    bad["traceparent"] = value
    assert not validator.is_valid(bad), value
print("PASS: actual PG examination event, privacy/quantity/quarantine/trace contract regressions")

if os.environ.get("INVENTORY_TEST_KAFKA_BROKERS"):
    broker_run = subprocess.run(
        ["go", "test", "-json", "-count=1", "-timeout=90s", "-run", "^TestReturnExaminationRealKafka$", "./internal/infrastructure/kafka"],
        cwd=root / "services/inventory-service", capture_output=True, text=True, timeout=120, check=True,
    )
    broker_text = "".join(json.loads(line).get("Output", "") for line in broker_run.stdout.splitlines())
    actual = [json.loads(line.partition("EXAMINATION_BROKER_CONTRACT=")[2]) for line in broker_text.splitlines() if "EXAMINATION_BROKER_CONTRACT=" in line]
    assert len(actual) == 1, "The actual delivery worker/broker must emit one contract event"
    validator.validate(actual[0])
    print("PASS: actual acknowledged Kafka examination delivery matches canonical event schema")

api = yaml.safe_load((root / "docs/03_api_specs/admin-stable.openapi.yaml").read_text(encoding="utf-8"))
markers = {"EXAMINATION_HTTP_CONTEXT=": ("ReturnExaminationContextV1", 2),
           "EXAMINATION_HTTP_RESULT=": ("ReturnExaminationV1", 1),
           "EXAMINATION_HTTP_ERROR=": ("Error", 1)}
for marker, (name, count) in markers.items():
    payloads = [json.loads(line.partition(marker)[2]) for line in output_text.splitlines() if marker in line]
    assert len(payloads) == count, marker
    schema = {"components": api["components"], "$ref": "#/components/schemas/" + name}
    http_validator = Draft202012Validator(schema, format_checker=FormatChecker())
    for payload in payloads:
        http_validator.validate(payload if name == "Error" else payload["data"])
print("PASS: native HTTP pre/post context, original replay and shared Error match OpenAPI")

# Exercise the real Care repository/HTTP projection against a fresh disposable
# schema on the same test database, not a separately maintained response fixture.
care_run = subprocess.run(
    ["go", "test", "-json", "-count=1", "-timeout=90s", "-run", "^TestReturnExaminationReadAuditedHTTP$", "./internal/repository/postgres"],
    cwd=root / "services/care-service",
    env=dict(os.environ, CARE_TEST_DATABASE_URL=os.environ["INVENTORY_TEST_DB_URL"]),
    capture_output=True, text=True, timeout=120, check=True,
)
care_text = "".join(json.loads(line).get("Output", "") for line in care_run.stdout.splitlines())
for marker, name in [("CARE_EXAMINATION_EMPTY=", "CareReturnExaminationProjectionV1"),
                     ("CARE_EXAMINATION_OBSERVED=", "CareReturnExaminationProjectionV1"),
                     ("CARE_EXAMINATION_ERROR=", "Error")]:
    payloads = [json.loads(line.partition(marker)[2]) for line in care_text.splitlines() if marker in line]
    assert len(payloads) == 1, marker
    projection_validator = Draft202012Validator(
        {"components": api["components"], "$ref": "#/components/schemas/" + name},
        format_checker=FormatChecker(),
    )
    projection_validator.validate(payloads[0] if name == "Error" else payloads[0]["data"])
print("PASS: actual Care audited empty/observed/error HTTP responses match OpenAPI")
