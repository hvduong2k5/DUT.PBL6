import importlib
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

fixture = importlib.import_module("test-web-identity")
THROTTLED = b"Received status code 429 from server: Too Many Requests"


class GradleRetryTest(unittest.TestCase):
    def build(self, attempts):
        def run(command, cwd, stdout, stderr):
            self.assertEqual(command[-2:], ["test", "bootJar"])
            self.assertIs(stdout, stderr)
            failure = next(attempts)
            if failure:
                stdout.write(failure)
                raise subprocess.CalledProcessError(1, command)

        with tempfile.TemporaryDirectory() as temp:
            fixture.build_gradle(run, "gradle", "identity", Path(temp))
            return (Path(temp) / "identity-build.log").read_bytes()

    @patch.object(fixture.time, "sleep")
    def test_recovery_preserves_log(self, sleep):
        self.assertEqual(self.build(iter([THROTTLED, None])), THROTTLED)
        sleep.assert_called_once_with(15)

    @patch.object(fixture.time, "sleep")
    def test_no_retry_of_test_failure_after_throttle(self, sleep):
        with self.assertRaises(subprocess.CalledProcessError):
            self.build(iter([THROTTLED, b"test failed"]))
        sleep.assert_called_once_with(15)

    @patch.object(fixture.time, "sleep")
    def test_bounded_attempts(self, sleep):
        with self.assertRaises(subprocess.CalledProcessError):
            self.build(iter([THROTTLED] * 3))
        self.assertEqual(sleep.call_count, 2)
