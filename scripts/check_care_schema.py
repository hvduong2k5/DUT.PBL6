"""Compare an immutable Care candidate with a restricted, read-only ledger export."""
import hashlib
import ipaddress
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

MIGRATIONS = "services/care-service/migrations"


def expected(candidate):
    if not re.fullmatch("[0-9a-f]{40}", candidate):
        raise ValueError("invalid candidate")
    tree = subprocess.check_output(["git", "ls-tree", "-z", candidate + ":" + MIGRATIONS])
    rows = []
    for entry in tree.split(b"\0"):
        if not entry.endswith(b".up.sql"):
            continue
        metadata, filename = entry.split(b"\t", 1)
        mode, kind, oid = metadata.decode().split()
        name = filename.decode()
        match = re.fullmatch(r"([0-9]{6})_[a-z0-9_]+\.up\.sql", name)
        if not match or kind != "blob" or mode not in ("100644", "100755"):
            raise ValueError("invalid migration entry")
        version = int(match[1])
        if not version or (rows and version <= rows[-1][0]):
            raise ValueError("duplicate or invalid version")
        sql = subprocess.check_output(["git", "cat-file", "blob", oid])
        rows.append((version, name, hashlib.sha256(sql).hexdigest()))
    if not rows:
        raise ValueError("empty migration set")
    return rows


def ledger():
    key = os.environ.pop("CARE_LEDGER_KEY", "")
    host_key = os.environ.get("CARE_LEDGER_HOST_KEY", "").strip()
    host = str(ipaddress.IPv4Address(os.environ["VPS_IP"]))
    if not key.strip() or not re.fullmatch(r"ssh-ed25519 [A-Za-z0-9+/]+=*", host_key):
        raise ValueError("missing or invalid SSH configuration")
    with tempfile.TemporaryDirectory() as tmp:
        identity = Path(tmp, "identity")
        identity.touch(mode=0o600)
        identity.write_text(key.strip() + "\n")
        known = Path(tmp, "known_hosts")
        known.write_text(f"{host} {host_key}\n")
        return subprocess.check_output([
            "ssh", "-F", "/dev/null", "-T", "-i", str(identity),
            "-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes",
            "-o", "ConnectTimeout=8", "-o", "StrictHostKeyChecking=yes",
            "-o", "GlobalKnownHostsFile=/dev/null", "-o", f"UserKnownHostsFile={known}",
            f"care-ledger@{host}", "care-ledger-v1",
        ], text=True, timeout=25, stdin=subprocess.DEVNULL)


def verify(candidate):
    actual = ledger().splitlines()
    required = expected(candidate)
    if actual != [f"{v}\t{name}\t{sha}" for v, name, sha in required]:
        raise ValueError("history mismatch")
    print(f"Verified {len(required)} Care migrations through {required[-1][0]:06d}")


if __name__ == "__main__":
    try:
        verify(os.environ["CANDIDATE"])
    except (KeyError, OSError, ValueError, subprocess.SubprocessError):
        sys.exit("::error::Care ledger unavailable or inconsistent with candidate. Stop and review the authorized migration job.")
