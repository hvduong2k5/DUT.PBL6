"""Exercise the production smoke function without making any network requests."""

import os
import subprocess
import textwrap
import unittest
from pathlib import Path


class CartSmokeTest(unittest.TestCase):
    def test_challenge_and_outage(self):
        workflow = Path(__file__).resolve().parents[1] / ".github/workflows/cd-deploy-v2.yml"
        source = workflow.read_text(encoding="utf-8").split("          check_cart() {", 1)[1]
        function = "check_cart() {\n" + textwrap.dedent(source.split("          fail=0", 1)[0])
        mock = """
set -uo pipefail
VPS_IP=127.0.0.1
sleep() { :; }
curl() {
    [[ "$2" = -o && "$*" = *"/api/v1/cart" ]] || return 2
    printf '%s' "$BODY" > "$3"
    printf '%s' "$CODE"
}
"""
        for code, body, expected in [
            ("401", '{"code":"UNAUTHENTICATED"}', 0),
            ("401", '{"error":{"code":"UNAUTHENTICATED"}}', 0),
            ("401", '{"message":"gateway"}', 1),
            ("401", "invalid", 1),
            ("503", '{"code":"UNAUTHENTICATED"}', 1),
            ("200", "{}", 1),
        ]:
            with self.subTest(code=code, body=body):
                result = subprocess.run(
                    [os.environ.get("BASH_EXE", "bash"), "-c", mock + function + "\ncheck_cart"],
                    env={**os.environ, "CODE": code, "BODY": body},
                    capture_output=True,
                    text=True,
                    timeout=20,
                )
                self.assertEqual(result.returncode, expected, result.stderr)
                self.assertEqual(result.stdout.count("Order cart ->"), 6 if expected else 1)


if __name__ == "__main__":
    unittest.main()
