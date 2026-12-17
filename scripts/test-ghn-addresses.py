import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("ghn_addresses", Path(__file__).with_name("check-ghn-addresses.py"))
audit = importlib.util.module_from_spec(spec)
spec.loader.exec_module(audit)


class AddressAuditTests(unittest.TestCase):
    def test_exact_and_alias_are_not_equivalent_proof(self):
        row = {"_id": 100, "name": "Huế", "extension_names": ["Thành phố Huế"], "status": 1}
        self.assertEqual(audit.compare_name({"code": "46", "name": "Huế"}, [row])["result"], "EXACT")
        self.assertEqual(audit.compare_name({"code": "46", "name": "Thành phố Huế"}, [row])["result"], "REVIEW_REQUIRED")

    def test_missing_disabled_and_ambiguous_fail_closed(self):
        unit = {"code": "19753", "name": "Phường Phú Xuân"}
        row = {"_id": 101, "name": unit["name"], "status": 1}
        self.assertEqual(audit.compare_name(unit, [dict(row, status=2)])["result"], "MISSING")
        self.assertEqual(audit.compare_name(unit, [row, dict(row, _id=102)])["result"], "AMBIGUOUS")
        self.assertEqual(audit.compare_name(dict(unit, name="Phu Xuan"), [row])["result"], "MISSING")

    def test_redirect_is_not_followed_with_credentials(self):
        self.assertIsNone(audit.NoRedirect().redirect_request(None, None, 302, "", {}, "https://other.invalid"))


if __name__ == "__main__":
    unittest.main()
