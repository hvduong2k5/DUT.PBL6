"""Validate real signed-JWT/isolated-PostgreSQL disposal HTTP responses."""
import json
import os
from pathlib import Path
import subprocess

from jsonschema import Draft202012Validator, Draft7Validator, FormatChecker
import yaml

root = Path(__file__).resolve().parents[1]
if not os.environ.get("INVENTORY_TEST_DB_URL"):
    raise SystemExit("Requires disposable INVENTORY_TEST_DB_URL; never use a live database")
api = yaml.safe_load((root / "docs/03_api_specs/admin-stable.openapi.yaml").read_text(encoding="utf-8"))
base = "/api/v1/admin/inventory/return-inspections/{requestID}"
operations = {
    "read": api["paths"][base + "/disposal"]["get"],
    "propose": api["paths"][base + "/disposal-proposals"]["post"],
    "decide": api["paths"][base + "/disposal-proposals/{proposalID}/decision"]["post"],
    "complete": api["paths"][base + "/disposal-proposals/{proposalID}/completion"]["post"],
}
for suffix in ["/disposal", "/disposal-proposals", "/disposal-proposals/{proposalID}/decision", "/disposal-proposals/{proposalID}/completion"]:
    path = api["paths"][base + suffix]
    assert path["servers"] == [{"url": "https://inventory.internal"}]
for operation in operations.values():
    assert operation["security"] == [{"bearerAuth": []}]
    assert "401" in operation["responses"] and "403" in operation["responses"]
for name in ["ReturnDisposalContextV1", "ReturnDisposalCommandReceiptV1", "ReturnDisposalProposalCommandV1", "ReturnDisposalDecisionCommandV1", "ReturnDisposalCompletionCommandV1"]:
    Draft202012Validator.check_schema(api["components"]["schemas"][name])
run = subprocess.run(
    ["go", "test", "-json", "-count=1", "-timeout=120s", "-run", "^TestDisposalHTTPActualJWTAndPostgresPlanningFlow$", "./internal/returninspection"],
    cwd=root / "services/inventory-service", capture_output=True, text=True, timeout=180, check=True,
)
output = "".join(json.loads(line).get("Output", "") for line in run.stdout.splitlines())
records = [json.loads(line.partition("DISPOSAL_HTTP=")[2]) for line in output.splitlines() if "DISPOSAL_HTTP=" in line]
assert records, "Actual HTTP observations are required"
seen = set()
for record in records:
    status = record["status"]
    if status >= 400:
        schema = {"$ref": "#/components/schemas/Error"}
    else:
        kind = "read" if record["method"] == "GET" else "decide" if record["path"].endswith("/decision") else "complete" if record["path"].endswith("/completion") else "propose"
        seen.add((kind, status))
        response = operations[kind]["responses"][str(status)]
        if "$ref" in response:
            response = api["components"]["responses"][response["$ref"].split("/")[-1]]
        schema = response["content"]["application/json"]["schema"]
    Draft202012Validator({"components": api["components"], **schema}, format_checker=FormatChecker()).validate(record["body"])
assert {("read", 200), ("propose", 201), ("propose", 200), ("decide", 201), ("decide", 200), ("complete", 201), ("complete", 200)} <= seen
assert {400, 401, 403, 404, 405, 409, 413, 415, 503} <= {record["status"] for record in records}
event_run = subprocess.run(
    ["go", "test", "-json", "-count=1", "-timeout=120s", "-run", "^TestDisposalCompletionRecordsResultAtomicallyAndReplaysFrozenReceipt$", "./internal/returninspection"],
    cwd=root / "services/inventory-service", capture_output=True, text=True, timeout=180, check=True,
)
event_output = "".join(json.loads(line).get("Output", "") for line in event_run.stdout.splitlines())
events = [json.loads(line.partition("DISPOSAL_EVENT=")[2]) for line in event_output.splitlines() if "DISPOSAL_EVENT=" in line]
assert events, "An actual retained disposal event is required"
event_schema = json.loads((root / "packages/events/schemas/inventory/v1/return_disposal_completed.event.json").read_text(encoding="utf-8"))
Draft7Validator.check_schema(event_schema)
for event in events:
    Draft7Validator(event_schema, format_checker=FormatChecker()).validate(event)
print(f"PASS: {len(events)} actual disposal result event(s) match the shared event schema")
print(f"PASS: {len(records)} actual disposal HTTP observations match shared OpenAPI; private server and staff security overrides retained")
