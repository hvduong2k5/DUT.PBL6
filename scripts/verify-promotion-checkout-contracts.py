"""Contract guards for Promotion's Order/web/Kong integration (MVP requirements.txt)."""
import copy
import json
from pathlib import Path
import re
import sqlite3
import unittest

import yaml
from jsonschema import Draft202012Validator, FormatChecker
from openapi_schema_validator import OAS30Validator

ROOT = Path(__file__).resolve().parents[1]


class PromotionCheckoutContracts(unittest.TestCase):
    def test_merged_contracts_do_not_silently_overwrite_duplicate_yaml_keys(self):
        class UniqueKeyLoader(yaml.SafeLoader):
            def construct_mapping(loader, node, deep=False):
                keys = set()
                for key_node, _ in node.value:
                    key = loader.construct_object(key_node, deep=deep)
                    if key in keys:
                        raise AssertionError(f"Duplicate YAML key {key!r} at line {key_node.start_mark.line + 1}")
                    keys.add(key)
                return super().construct_mapping(node, deep=deep)

        for name in ("docs/03_api_specs/customer-stable.openapi.yaml",
                     "docs/03_api_specs/admin-stable.openapi.yaml",
                     "services/order-service/docs/contracts/order-service.openapi.yaml"):
            with self.subTest(contract=name):
                yaml.load((ROOT / name).read_text(encoding="utf-8"), Loader=UniqueKeyLoader)

    def test_identity_seed_grants_promotion_without_role_or_scope_bypass(self):
        seed = ROOT / "services/identity-service/src/main/resources/db/migration/V32__seed_promotion_permissions.sql"
        versions = [int(p.name.split("__", 1)[0][1:]) for p in seed.parent.glob("V*__*.sql")]
        self.assertEqual(len(versions), len(set(versions)), "Duplicate Identity migration version")
        self.assertTrue((seed.parent / "V22__seed_finance_payment_case_and_refund_permissions.sql").is_file())
        self.assertTrue((seed.parent / "V31__seed_procurement_permissions.sql").is_file())
        # This seed uses portable INSERT/SELECT/ON CONFLICT only. Run it twice
        # against a memory database; the Java JDBC test separately covers PostgreSQL.
        with sqlite3.connect(":memory:") as db:
            db.executescript("""
                CREATE TABLE iam_permissions(permission_code TEXT PRIMARY KEY,resource_code TEXT,action_code TEXT,
                  risk_level TEXT,scope_required BOOLEAN,description TEXT,UNIQUE(resource_code,action_code));
                CREATE TABLE iam_roles(role_id TEXT PRIMARY KEY,role_code TEXT,is_enabled BOOLEAN,archived_at TEXT);
                CREATE TABLE iam_role_permissions(role_id TEXT REFERENCES iam_roles,permission_code TEXT REFERENCES iam_permissions,
                  PRIMARY KEY(role_id,permission_code));
                INSERT INTO iam_roles VALUES ('active','ADMIN',TRUE,NULL),('disabled','ADMIN',FALSE,NULL),
                  ('archived','ADMIN',TRUE,'2026-01-01'),('other','FINANCE',TRUE,NULL);
            """)
            sql = seed.read_text(encoding="utf-8")
            db.executescript(sql)
            db.executescript(sql)
            self.assertEqual(db.execute("SELECT role_id,permission_code FROM iam_role_permissions ORDER BY permission_code").fetchall(),
                             [("active", "PROMOTION_MANAGE"), ("active", "PROMOTION_VIEW")])
            self.assertEqual(db.execute("SELECT count(*) FROM iam_permissions WHERE scope_required=TRUE").fetchone()[0], 2)
        spec = yaml.safe_load((ROOT / "docs/03_api_specs/admin-stable.openapi.yaml").read_text(encoding="utf-8"))
        auth = spec["x-promotion-backend-authorization"]
        self.assertEqual(auth["read-grant"], "PROMOTION_VIEW#GLOBAL")
        self.assertEqual(auth["mutation-grant"], "PROMOTION_MANAGE#GLOBAL")
        self.assertFalse(auth["role-bypass"])
        self.assertEqual(ROOT / auth["identity-seed"], seed)

    def test_sandbox_order_snapshot_preserves_discount_fields_and_strict_shape(self):
        spec = yaml.safe_load((ROOT / "services/order-service/docs/contracts/order-service.sandbox-3.1.openapi.yaml").read_text(encoding="utf-8"))

        def expand(value):
            if isinstance(value, list):
                return [expand(item) for item in value]
            if not isinstance(value, dict):
                return value
            if "$ref" in value:
                return expand(spec["components"]["schemas"][value["$ref"].rsplit("/", 1)[1]])
            return {key: expand(child) for key, child in value.items()}

        # Both the quote endpoint and Order.snapshot serialize domain.Quote,
        # including zero discounts when the Promotion provider is disabled.
        quote = dict(catalog_snapshot_id="catalog-1", catalog_expires_at="2026-11-14T11:00:00Z",
                     shipping_quote_reference="shipping-1", quote_id="quote-1", cart_revision=1,
                     payment_method="VIETQR", items=[dict(sku_code="MX-GION-500G", quantity=1)],
                     address=dict(recipient_name="Synthetic Customer", phone="+84905123456",
                                  street="Test only", ward_code="HUE-01", province_code="75"),
                     subtotal=110000, shipping_fee=25000, final_amount=135000,
                     expires_at="2026-11-14T10:49:00Z", shipping_expires_at="2026-11-14T10:49:00Z",
                     merchandise_discount=0, shipping_discount=0)
        schemas = spec["components"]["schemas"]
        for name, schema in [("Quote", schemas["Quote"]), ("Order.snapshot", schemas["Order"]["properties"]["snapshot"])]:
            validator = OAS30Validator(expand(schema), format_checker=FormatChecker())
            with self.subTest(schema=name):
                validator.validate(quote)
                legacy = {k: v for k, v in quote.items() if k not in ("merchandise_discount", "shipping_discount")}
                validator.validate(legacy)
                for field in ("merchandise_discount", "shipping_discount"):
                    for invalid in (-1, "0"):
                        self.assertFalse(validator.is_valid({**quote, field: invalid}))
                self.assertFalse(validator.is_valid({**quote, "unexpected_discount": 1}))

    def test_snapshot_versions_and_voucher_shape(self):
        base = ROOT / "services/order-service/testdata"
        schema = json.loads((base / "order-snapshot.v1.schema.json").read_text(encoding="utf-8"))
        Draft202012Validator.check_schema(schema)
        validator = Draft202012Validator(schema, format_checker=FormatChecker())
        fixtures = json.loads((base / "order-snapshot.v1.examples.json").read_text(encoding="utf-8"))["cases"]
        for case in fixtures:
            validator.validate(case["snapshot"])
        voucher = copy.deepcopy(fixtures[0]["snapshot"])
        voucher["snapshot_schema_version"] = "1.1"
        voucher["policies"]["promotion_policy_version"] = "promotion-voucher-1"
        voucher["money"]["merchandise_discount"] = 1000
        voucher["money"]["final_amount"] -= 1000
        voucher["voucher"] = dict(code="WELCOME", discount_type="FIXED_AMOUNT", discount_amount=1000,
                                  policy_version="promotion-voucher-1", valid_until=voucher["shipping"]["valid_until"],
                                  hold_id="10000000-0000-4000-8000-000000000001",
                                  hold_expires_at=voucher["shipping"]["valid_until"])
        validator.validate(voucher)
        voucher["snapshot_schema_version"] = "1.0"
        self.assertTrue(list(validator.iter_errors(voucher)), "v1.0 must keep its original no-discount semantics")

    def test_gateway_exposes_only_the_intended_promotion_surfaces(self):
        gateway = yaml.safe_load((ROOT / "services/api-gateway/config/kong.yml").read_text(encoding="utf-8"))
        service = next(s for s in gateway["services"] if s["name"] == "promotion-service")
        self.assertEqual(service["url"], "http://promotion-service:8017")
        self.assertEqual(service["retries"], 0)
        routes = service["routes"]
        for path, method in [("/api/v1/promotions/vouchers", "GET"), ("/api/v1/loyalty/points", "GET"),
                             ("/api/v1/admin/coupons", "POST")]:
            self.assertTrue(any(method in r["methods"] and any(
                re.match(p[1:], path) if p.startswith("~") else path.startswith(p) for p in r["paths"]
            ) for r in routes), (path, method))
        self.assertFalse(any("internal" in p for r in routes for p in r["paths"]))

    def test_customer_ticket_scan_errors_match_across_identity_and_web(self):
        spec = ROOT / "docs/03_api_specs/customer-stable.openapi.yaml"
        stable = yaml.safe_load(spec.read_text(encoding="utf-8"))
        for prefix in ("/api/v1/care-api", "/api/support"):
            path = prefix + "/media/upload-sessions/{fileId}/complete"
            responses = stable["paths"][path]["post"]["responses"]
            for status, code in (("422", "MEDIA_UNSAFE"), ("503", "MEDIA_SCAN_UNAVAILABLE")):
                with self.subTest(path=path, status=status):
                    body = responses[status]["content"]["application/json"]
                    self.assertEqual(body["schema"]["$ref"], "#/components/schemas/Error")
                    self.assertEqual(body["example"]["code"], code)
                    self.assertTrue(body["example"]["requestId"])

    def test_customer_stable_checkout_matches_the_provider_projection(self):
        base = ROOT / "docs/03_api_specs"
        stable = yaml.safe_load((base / "customer-stable.openapi.yaml").read_text(encoding="utf-8"))
        self.assertEqual(stable["info"]["version"], "3.0.0")
        for path, method, success_statuses in (
            ("/api/v1/checkout/quote", "post", {"200"}),
            ("/api/v1/checkout", "post", {"201", "202"}),
            ("/api/v1/checkout-operations/{id}", "get", {"200"}),
        ):
            operation = stable["paths"][path][method]
            self.assertEqual(operation["security"], [{"bearerAuth": []}, {"customerSession": []}, {"guestSession": []}])
            self.assertEqual({status for status in operation["responses"] if status.startswith("2")}, success_statuses)
        quote_request = stable["paths"]["/api/v1/checkout/quote"]["post"]["requestBody"]
        self.assertIn("voucher_code", quote_request["content"]["application/json"]["schema"]["properties"])
        quote = stable["components"]["schemas"]["MvpOrderQuote"]["properties"]
        self.assertIn("merchandise_discount", quote)
        self.assertIn("shipping_discount", quote)
        operation = stable["components"]["schemas"]["MvpOrderCheckoutOperation"]
        self.assertEqual(operation["properties"]["order_id"]["type"], ["string", "null"])


if __name__ == "__main__":
    unittest.main()
