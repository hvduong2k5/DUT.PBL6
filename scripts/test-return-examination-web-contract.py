"""Validate actual Web BFF test responses against shared OpenAPI; no live services."""
import json
import os
from pathlib import Path
import subprocess

from jsonschema import Draft202012Validator, FormatChecker
import yaml

root = Path(__file__).resolve().parents[1]
env = {**os.environ, "RETURN_EXAMINATION_CONTRACT_PROBE": "true", "FORCE_COLOR": "0", "NO_COLOR": "1"}
run = subprocess.run(
    ["npm.cmd" if os.name == "nt" else "npm", "test", "--", "src/features/employee/return-examination/server.test.ts", "--reporter=verbose"],
    cwd=root / "apps/web-user", env=env, capture_output=True, text=True, encoding="utf-8", timeout=120, check=True,
)
marker = "WEB_EXAMINATION_CONTRACT="
payloads = [json.loads(line.partition(marker)[2]) for line in run.stdout.splitlines() if marker in line]
assert len(payloads) == 1, "The actual BFF test must emit one contract probe"
wire = payloads[0]
api = yaml.safe_load((root / "docs/03_api_specs/admin-stable.openapi.yaml").read_text(encoding="utf-8"))
path = api["paths"]["/api/admin/return-goods/requests/{requestID}/examination"]
assert path["get"]["security"] == path["post"]["security"] == [{"employeeIdentitySession": []}, {"companyOidcCookie": []}]
assert api["components"]["securitySchemes"]["employeeIdentitySession"]["name"] == "OMAMA_SESSION"
assert len(wire["contexts"]) == 2
checks = [(wire["contexts"][0], path["get"]["responses"]["200"]["content"]["application/json"]["schema"]),
          (wire["contexts"][1], path["get"]["responses"]["200"]["content"]["application/json"]["schema"]),
          (wire["command"], path["post"]["requestBody"]["content"]["application/json"]["schema"]),
          (wire["recorded"], {"$ref": "#/components/responses/ReturnExaminationRecorded/content/application~1json/schema"}),
          (wire["error"], {"$ref": "#/components/schemas/Error"})]
for payload, schema in checks:
    validator = Draft202012Validator({"components": api["components"], **schema}, format_checker=FormatChecker())
    validator.validate(payload)
    assert not validator.is_valid({**payload, "private_unexpected": "must not leak"})
print("PASS: actual Web BFF pre/post context, original command, result and safe Error match OpenAPI")
