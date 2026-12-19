"""Check actual Identity HTTP relay test output against the shared OpenAPI contract.

Run Identity Gradle tests first. Providers/claims in these tests are local fixtures,
not proof of live IdP/native Inventory/browser acceptance.
"""
import json
from pathlib import Path
import xml.etree.ElementTree as ET

from jsonschema import Draft202012Validator, FormatChecker
import yaml

root = Path(__file__).resolve().parents[1]
report = root / "services/identity-service/build/test-results/test/TEST-com.hvduong.identity.api.account.AdminReturnExaminationProxyTest.xml"
suite = ET.parse(report).getroot()
assert int(suite.attrib["failures"]) == int(suite.attrib["errors"]) == 0
outputs = "\n".join(node.text or "" for node in suite.findall("system-out"))
api = yaml.safe_load((root / "docs/03_api_specs/admin-stable.openapi.yaml").read_text(encoding="utf-8"))
path = api["paths"]["/api/v1/admin/return-goods-api/requests/{requestID}/examination"]
assert path["get"]["security"] == path["post"]["security"] == [{"bearerAuth": []}, {"employeeIdentitySession": []}]
assert api["components"]["securitySchemes"]["employeeIdentitySession"]["name"] == "OMAMA_SESSION"
markers = {
    "EXAMINATION_RELAY_CONTEXT=": (path["get"]["responses"]["200"]["content"]["application/json"]["schema"], 2),
    "EXAMINATION_RELAY_COMMAND=": (path["post"]["requestBody"]["content"]["application/json"]["schema"], 1),
    "EXAMINATION_RELAY_RESULT=": ({"$ref": "#/components/responses/ReturnExaminationRecorded/content/application~1json/schema"}, 1),
    "EXAMINATION_RELAY_ERROR=": ({"$ref": "#/components/schemas/Error"}, 1),
}
for marker, (schema, count) in markers.items():
    payloads = [json.loads(line.partition(marker)[2]) for line in outputs.splitlines() if marker in line]
    assert len(payloads) == count, marker
    validator = Draft202012Validator({"components": api["components"], **schema}, format_checker=FormatChecker())
    for payload in payloads:
        validator.validate(payload)
        assert not validator.is_valid({**payload, "private_unexpected": "must not leak"}), marker
print("PASS: actual Identity relay pre/post context, command, recorded result and shared Error match OpenAPI")
