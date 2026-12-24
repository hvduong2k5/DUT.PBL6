"""Compare tracked SQL bytes with the deployed Git tags, without DB access."""
import re
import subprocess
import sys

ROOTS = {
    "identity": "services/identity-service/src/main/resources/db/migration",
    "order": "services/order-service/migrations",
}
PATTERNS = {
    "identity": r"V([0-9]+)__[^/]+\.sql",
    "order": r"([0-9]{6})_[^/]+\.(up|down)\.sql",
}


def snapshot(ref, service):
    tree = f"{ref}:{ROOTS[service]}"
    raw = subprocess.check_output(["git", "ls-tree", "-rz", tree])
    files = {}
    for entry in raw.rstrip(b"\0").split(b"\0"):
        meta, name = entry.decode().split("\t", 1)
        if name.lower().endswith(".sql"):
            mode, kind, oid = meta.split()
            if kind != "blob" or mode not in ("100644", "100755"):
                raise ValueError(f"Expected a regular file: {name!r}")
            files[name] = oid
    if not files:
        raise ValueError(f"No SQL found in {tree}")
    return files


def compare(service, deployed, candidate):
    errors = []
    for name, oid in deployed.items():
        if candidate.get(name) != oid:
            errors.append(f"deployed SQL changed or missing: {name!r}")
    seen = {}
    highest = 0
    added = []
    for name in sorted(candidate):
        match = re.fullmatch(PATTERNS[service], name)
        if not match or int(match[1]) < 1:
            errors.append(f"invalid migration name: {name!r}")
            continue
        version = int(match[1])
        direction = match[2] if service == "order" else "up"
        key = version, direction
        if key in seen:
            errors.append(f"duplicate version: {seen[key]!r} and {name!r}")
        seen[key] = name
        if name in deployed:
            highest = max(highest, version)
        else:
            added.append((version, name))
    for version, name in added:
        if version <= highest:
            errors.append(f"new SQL at or below deployed version {highest}: {name!r}")
    if service == "identity":
        next_version = highest + 1
        for version, name in sorted(added):
            if version != next_version:
                errors.append(f"expected next Identity migration V{next_version}, found {name!r}")
            next_version += 1
    for version, direction in seen:
        if direction == "down" and (version, "up") not in seen:
            errors.append(f"missing up migration for {version}")
    return errors


if __name__ == "__main__":
    service, baseline, head = sys.argv[1:]
    old = snapshot(baseline, service)
    new = snapshot(head, service)
    print(f"{service}: {len(old)} deployed SQL files, {len(new)} candidate SQL files")
    issues = compare(service, old, new)
    for issue in issues:
        print(issue)
    sys.exit(bool(issues))
