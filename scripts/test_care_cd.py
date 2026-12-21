"""Run the actual CD shell steps against disposable Git, PostgreSQL and API fixtures."""
import hashlib
import json
import os
from pathlib import Path
import subprocess as sp
import tempfile
import unittest
from unittest.mock import patch

import yaml
import check_care_schema as schema

ROOT = Path(__file__).resolve().parents[1]
WORKFLOW = yaml.safe_load((ROOT / ".github/workflows/cd-deploy-v2.yml").read_text())
JOBS = WORKFLOW["jobs"]
STEPS = JOBS["deploy"]["steps"]
CONFIG = dict(build_pack="dockercompose", base_directory="/services/care-service",
              docker_compose_location="/compose.coolify.yaml", health_check_path="/health/ready",
              fqdn=None, ports_mappings="", git_branch="cd-candidate",
              git_commit_sha="HEAD", health_check_enabled=True, status="running:healthy")
MOCK = r"""
sleep() { :; }
gh() {
  [[ "$*" == *"/runs/123/attempts/2/jobs?"* ]] || return 1
  echo "$JOBS_JSON"
}
curl() {
  local file='' url='' method=GET
  while (( $# )); do
    case "$1" in
      -o) shift; file=$1 ;;
      -X) shift; method=$1 ;;
      https://*) url=$1 ;;
    esac
    shift
  done
  printf '%s %s\n' "$method" "$url" >> requests
  case "$method $url" in
    'GET https://coolify.invalid/api/v1/applications') echo '[]' > "$file"; echo 200 ;;
    'GET https://coolify.invalid/api/v1/applications/fake-care') echo "$CONFIG" ;;
    'POST https://coolify.invalid/api/v1/deploy?uuid=fake-care&force=true')
      echo '{"deployments":[{"deployment_uuid":"build-1"}]}' > "$file"; echo "$POST_STATUS" ;;
    'GET https://coolify.invalid/api/v1/deployments/build-1') echo "$BUILD" ;;
    *) return 1 ;;
  esac
}
"""


def step(name):
    return next(s for s in STEPS if s.get("name", "").startswith(name))


class CareCD(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        here = Path.cwd()
        self.addCleanup(os.chdir, here)
        os.chdir(tmp.name)
        self.git("init", "-q")
        self.git("remote", "add", "origin", ".")
        self.write(".github/workflows/dev-gate.yml", "    uses: ./.github/workflows/care-service.yml\n")
        self.write(".github/workflows/care-service.yml", "on: workflow_call\n")
        self.old = self.commit()
        self.write("services/care-service/compose.coolify.yaml", "services: {}\n")
        self.write(schema.MIGRATIONS + "/000001_init.up.sql", "SELECT 1;\n")
        self.sha = self.commit()
        self.env = dict(PATH=os.environ["PATH"], HOME=tmp.name, GITHUB_OUTPUT="output",
                        GITHUB_ENV="jobenv", GITHUB_RUN_ID="123", GITHUB_RUN_ATTEMPT="2",
                        GITHUB_REPOSITORY="fixture/fixture", APP="care", APP_UUID_CARE="fake-care",
                        APPS='["care"]', TOKEN="dummy", COOLIFY_BASE="https://coolify.invalid",
                        VPS_IP="127.0.0.1", CONFIG=json.dumps(CONFIG), POST_STATUS="200",
                        CARE_CONFIG_CHECK=WORKFLOW["env"]["CARE_CONFIG_CHECK"],
                        BUILD=json.dumps({"status": "finished", "commit": self.sha}),
                        CANDIDATE=self.sha, deployment="build-1", app_uuid="fake-care")

    def write(self, path, body):
        Path(path).parent.mkdir(parents=True, exist_ok=True)
        Path(path).write_text(body)

    def git(self, *args):
        return sp.check_output(["git", *args], text=True).strip()

    def commit(self):
        self.git("add", ".")
        self.git("-c", "user.name=fixture", "-c", "user.email=fixture@example.org",
                 "commit", "-qm", "test(cd): create isolated candidate fixture")
        return self.git("rev-parse", "HEAD")

    def shell(self, script, ok=True, **env):
        script = script.replace("${{ needs.advance.outputs.candidate }}", self.sha)
        result = sp.run(["bash", "-c", MOCK + script], env={**self.env, **env},
                        text=True, capture_output=True, timeout=12)
        self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)

    def detect(self, apps="", confirm="", ok=True, **env):
        Path("output").write_text("")
        script = next(s["run"] for s in JOBS["detect"]["steps"] if s.get("id") == "detect")
        self.shell(script, ok, REQUESTED_APPS=apps, FIRST_CARE_SHA=confirm,
                   GITHUB_EVENT_NAME="workflow_dispatch" if apps else "workflow_run",
                   **{"PREVIOUS": self.sha, **env})
        if ok:
            return json.loads(Path("output").read_text().split("apps=")[1])

    def test_first_deployment_and_legacy_candidates(self):
        self.assertNotIn("care", self.detect())
        self.assertEqual(self.detect("web"), ["web"])
        self.detect("all", ok=False)
        self.detect("care", ok=False)
        self.detect("care", self.old, ok=False)
        self.detect("care", self.sha, ok=False, PREVIOUS=self.old)
        self.detect("care", self.old, ok=False, CANDIDATE=self.old, PREVIOUS=self.old)
        self.assertEqual(self.detect("care", self.sha), ["care"])

    def test_reconcile_and_order(self):
        self.git("tag", "deployed/care", self.old)
        self.assertIn("care", self.detect())
        self.assertEqual(self.detect("web,care"), ["care", "web"])
        self.git("tag", "-f", "deployed/care", self.sha)
        self.assertNotIn("care", self.detect())

    def test_schema_and_web_gates_precede_post(self):
        trigger = STEPS.index(step("Trigger Coolify"))
        self.assertLess(STEPS.index(step("Verify the deployed Care")), trigger)
        self.assertEqual(step("Verify the deployed Care")["if"], "matrix.app == 'care'")
        guard = step("Require Care success")
        self.assertLess(STEPS.index(guard), trigger)
        self.assertIn("matrix.app == 'web'", guard["if"])
        self.assertIn("contains(fromJSON(needs.detect.outputs.apps), 'care')", guard["if"])
        self.assertEqual(JOBS["deploy"]["strategy"]["max-parallel"], 1)
        for state in ("failure", "cancelled", "skipped", None, "success"):
            payload = {"jobs": [{"name": "Deploy care", "conclusion": state}]}
            self.shell(guard["run"], state == "success", JOBS_JSON=json.dumps(payload))
        self.shell(guard["run"], False, JOBS_JSON='{"jobs":[]}')

    def test_coolify_private_config_checked_twice(self):
        pre = next(s["run"] for s in JOBS["authorize"]["steps"] if "run" in s)
        self.shell(pre)
        for field, value in (("ports_mappings", "8006:8006"), ("fqdn", "https://public.invalid"),
                             ("git_branch", "dev"), ("health_check_enabled", False),
                             ("health_check_path", "/health/live"), ("git_commit_sha", "other"),
                             ("base_directory", "/"), ("build_pack", "dockerfile"),
                             ("docker_compose_location", "/other.yml")):
            cfg = json.dumps({**CONFIG, field: value})
            self.shell(pre, False, CONFIG=cfg)
            self.shell(step("Trigger Coolify")["run"], False, CONFIG=cfg)
        self.assertNotIn("POST ", Path("requests").read_text())

    def test_coolify_readback_and_health_before_tag(self):
        trigger, poll, health, tag = [step(n) for n in (
            "Trigger Coolify", "Wait for the deployment", "Verify the new app", "Move the deployed")]
        self.assertEqual(sorted([trigger, poll, health, tag], key=STEPS.index), [trigger, poll, health, tag])
        self.assertIn('"care"', health["if"])
        self.shell(trigger["run"], False, POST_STATUS="403")
        self.shell(trigger["run"])
        self.assertIn("deployment=build-1", Path("jobenv").read_text())
        self.shell(poll["run"], False, BUILD='{"status":"finished","commit":"wrong"}')
        self.shell(poll["run"], False, BUILD='{"status":"failed"}')
        self.shell(poll["run"])
        self.shell(health["run"], False, CONFIG='{"status":"running:unhealthy"}')
        self.shell(health["run"])
        self.shell(tag["run"])
        self.assertEqual(self.git("rev-parse", "deployed/care"), self.sha)

    def test_real_read_only_export_and_history_drift(self):
        self.assertEqual(os.environ["PGDATABASE"], "care_ci")
        self.assertEqual(os.environ["PGHOST"], "127.0.0.1")
        sha = hashlib.sha256(b"SELECT 1;\n").hexdigest()
        sp.run(["psql", "-X", "-v", "ON_ERROR_STOP=1", "-c", f"""
            CREATE TABLE care_schema_migrations(version bigint PRIMARY KEY, name text, checksum_sha256 char(64));
            INSERT INTO care_schema_migrations VALUES(1,'000001_init.up.sql','{sha}');
        """], check=True)
        self.write("pg_service.conf", "[care_ledger]\ndbname=care_ci\noptions=-c default_transaction_read_only=on\n")
        data = sp.check_output(["sh", str(ROOT / "scripts/export-care-ledger.sh")], text=True,
                               env={**os.environ, "PGSERVICEFILE": str(Path("pg_service.conf").resolve()),
                                    "SSH_ORIGINAL_COMMAND": "care-ledger-v1"})
        with patch.object(schema, "ledger", return_value=data):
            schema.verify(self.sha)
        for bad in ("", data + data, data.replace(sha, "0"*64), data.replace("init", "old"),
                    data.replace("1\t", "2\t"), data + "2\tnew\t" + sha):
            with patch.object(schema, "ledger", return_value=bad), self.assertRaises(ValueError):
                schema.verify(self.sha)


if __name__ == "__main__":
    unittest.main()
