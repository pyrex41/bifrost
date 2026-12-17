#!/usr/bin/env python3
"""Exercise a real rolling adapter in disposable Bifrost clones. Never publish."""
import argparse
import json
import os
from pathlib import Path
import subprocess


def git(repo, *args):
    return subprocess.check_output(["git", "-C", repo, *args], text=True, timeout=120).strip()


def check(port, release, root, bifrost):
    version, digest = release["version"], release["sha256"]
    env = os.environ.copy()
    env.update(release.get("env", {}))
    args = [bifrost, "kernel", "upgrade", version, "--sha256", digest, "--execute"]
    for key in ("archive", "previous"):
        if key in release:
            args += ["--" + key, release[key]]

    def run(source, label):
        out = root / label
        subprocess.run([*args, "--out", out, source], check=True, timeout=3000, env=env)
        clone = out / "ports" / source.name
        pin = json.loads((clone / "bifrost-upgrade.json").read_text())
        if not pin.get("rolling") or (pin["baseline"], pin["digest"]) != (version, digest):
            raise SystemExit("review pin did not advance")
        return clone

    if git(port, "status", "--porcelain"):
        raise SystemExit("start with a clean committed checkout")
    # Both attempts must use one immutable input even if the local branch moves.
    snapshot = root / "input" / port.name
    git(root, "clone", "--quiet", "--no-hardlinks", "--", str(port.resolve()), str(snapshot.resolve()))
    candidate = run(snapshot, "candidate")
    retry = run(snapshot, "retry")
    if git(candidate, "write-tree") != git(retry, "write-tree"):
        raise SystemExit("non-deterministic staged trees")

    def composed(label):
        folder = root / label / "composed"
        return {p.relative_to(folder): p.read_bytes() for p in folder.rglob("*") if p.is_file()}

    if composed("candidate") != composed("retry"):
        raise SystemExit("non-deterministic composition")
    if git(candidate, "diff", "--cached", "--name-only"):
        git(candidate, "-c", "user.name=Bifrost", "-c", "user.email=test@example.invalid",
            "-c", "commit.gpgSign=false", "commit", "-qm", "Local upgrade fixture " + version)
    current = run(candidate, "current")
    if git(current, "status", "--porcelain") or composed("current") != composed("candidate"):
        raise SystemExit("installed release drift")
    print("PASS", port.name, version, flush=True)
    return candidate


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("port", type=Path)
    parser.add_argument("releases", type=Path, help="trusted JSON array of release inputs")
    parser.add_argument("out", type=Path)
    parser.add_argument("--bifrost", default="bifrost")
    args = parser.parse_args()
    releases = json.loads(args.releases.read_text())
    if not releases:
        parser.error("provide at least one release")
    args.out.mkdir()
    source = args.port.resolve()
    for i, release in enumerate(releases):
        root = args.out / str(i)
        root.mkdir()
        source = check(source, release, root, args.bifrost)
