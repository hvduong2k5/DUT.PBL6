"""Opt-in isolated CARE-RETURN-056 proof; not live IdP/browser/Inventory acceptance.

Requires explicit disposable CARE_TEST_DATABASE_URL and IDENTITY_TEST_JDBC_URL,
IDENTITY_TEST_DB_USER/PASSWORD, Go, Node/npm, Gradle and JDK21. Creates random test
schemas, never uses production configuration. Existing runtime flags stay off.
"""
import argparse
import os
from pathlib import Path
import shutil
import signal
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]


def stop_tree(process):
    if process.poll() is not None:
        return
    if os.name == "nt":
        subprocess.run(["taskkill.exe", "/PID", str(process.pid), "/T", "/F"],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=False)
    else:
        os.killpg(process.pid, signal.SIGTERM)
    try:
        process.wait(timeout=10)
    except subprocess.TimeoutExpired:
        if os.name != "nt":
            os.killpg(process.pid, signal.SIGKILL)
        process.wait(timeout=10)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--disposable-db", action="store_true", required=True,
                        help="Confirm both configured database URLs are disposable test databases")
    parser.add_argument("--gradle", default=shutil.which("gradle"))
    parser.add_argument("--skip-web-build", action="store_true", help="Use an existing matching production Next build")
    args = parser.parse_args()
    for name in ["CARE_TEST_DATABASE_URL", "IDENTITY_TEST_JDBC_URL", "IDENTITY_TEST_DB_USER", "IDENTITY_TEST_DB_PASSWORD"]:
        if not os.environ.get(name):
            raise SystemExit("Missing required disposable test configuration: " + name)
    if not args.gradle:
        raise SystemExit("Provide --gradle with an installed Gradle executable")
    env = os.environ.copy()
    # Actual credential values never appear in command arguments or console.
    for name in list(env):
        if name.startswith(("SHIPPING_", "SEPAY_", "KEYCLOAK_TEST_")):
            env.pop(name)
    env["JAVA_TOOL_OPTIONS"] = env.get("JAVA_TOOL_OPTIONS", "") + " -Duser.timezone=UTC"
    env["CARE_CHAIN_NODE"] = shutil.which("node") or "node"
    base = ROOT / ".tmp"
    base.mkdir(exist_ok=True)
    folder = Path(tempfile.mkdtemp(prefix="care-examination-chain-", dir=base))
    env["CARE_EXAMINATION_CHAIN_DIR"] = str(folder)
    if not args.skip_web_build:
        npm = shutil.which("npm.cmd" if os.name == "nt" else "npm")
        subprocess.run([npm, "run", "build"], cwd=ROOT / "apps/web-user", env=env, check=True, timeout=360)
    go = None
    with (folder / "care.log").open("w", encoding="utf-8") as log:
        try:
            go = subprocess.Popen([shutil.which("go") or "go", "test", "-count=1", "-v", "-timeout=12m",
                                   "-run", "^TestCareExaminationHTTPChainFixture$", "./internal/repository/postgres"],
                                  cwd=ROOT / "services/care-service", env=env, stdout=log, stderr=log,
                                  start_new_session=os.name != "nt")
            deadline = time.monotonic() + 180
            while not (folder / "care-ready.json").exists():
                if go.poll() is not None or time.monotonic() > deadline:
                    raise RuntimeError("Care fixture readiness failed; inspect the private test log")
                time.sleep(0.2)
            command = [args.gradle, "--no-daemon", "--offline", "test", "--tests",
                       "com.hvduong.identity.api.account.CareExaminationHttpChainTest", "--rerun-tasks"]
            with (folder / "identity.log").open("w", encoding="utf-8") as identity_log:
                identity = subprocess.Popen(command, cwd=ROOT / "services/identity-service", env=env,
                                            stdout=identity_log, stderr=identity_log,
                                            start_new_session=os.name != "nt")
                try:
                    if identity.wait(timeout=420) != 0:
                        raise RuntimeError("Identity/Next chain failed; inspect identity.log and web-chain.log")
                finally:
                    stop_tree(identity)
            (folder / "stop").touch()
            assert go.wait(timeout=20) == 0, "Care fixture assertions/cleanup failed"
            print("PASS: isolated Web -> Identity -> Care HTTP chain")
        finally:
            (folder / "stop").touch()
            if go is not None and go.poll() is None:
                try:
                    go.wait(timeout=20)
                except subprocess.TimeoutExpired:
                    stop_tree(go)
            print("Private synthetic fixture logs (not a live acceptance certificate): " + str(folder))


if __name__ == "__main__":
    main()
