#!/usr/bin/env bash
# Run from the checkout root. --freeze writes only precommitted opening
# manifests. Verification never runs a binary supplied by the results folder.
set -euo pipefail
if ! { [[ $# == 1 && $1 != --* ]] || [[ $# == 2 && $1 == --freeze ]]; }; then
  echo "usage: bash scripts/verify-vegetation.sh [--freeze] DIR" >&2
  exit 2
fi
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go build -o "$work/worldlab" ./cmd/worldlab
python3 - "$work" "$@" <<'PY'
import hashlib
import json
import subprocess
import sys
from pathlib import Path

work, out = Path(sys.argv[1]), Path(sys.argv[-1])
lab = work / "worldlab"
controls = ["lineage", "competition", "grove", "geometry", "products"]
forests = ["forest-basins", "forest-island"]
# Freeze 1 at 36b7a60. SHA-256 over sorted case/arm, input, run, region rows.
roots = {
    20261207: "25b85b60e11b6c88c8b93bf703cd824b89e6ff393c48ed6bb9ec001d52490d3b",
    20261219: "3eac2196d6fba4b955c0ac5b78df2887f0b5309ad365026b29752515b7b0e6ba",
}

def require(ok, message):
    if not ok:
        sys.exit(f"vegetation: {message}")

def sha(data):
    return hashlib.sha256(data).hexdigest()

def commitment(raw, run):
    regions = json.dumps(json.loads(raw)["regions"], separators=(",", ":")).encode()
    return f"{sha(raw)} {run} {sha(regions)}"

def plan(seed):
    rows = []
    for case in (controls if seed == 20261207 else []) + forests:
        dst = work / f"{seed}-{case}"
        result = subprocess.run([lab, "vegetation", "-case", case, "-seed", str(seed),
                                 "-inputs-only", "-out", dst], stderr=subprocess.PIPE, text=True)
        require(result.returncode == 0, result.stderr)
        for line in result.stderr.splitlines():
            name, _, run = line.split()
            raw = (dst / name.split("/")[1] / "inputs.json").read_bytes()
            rows.append(name + " " + commitment(raw, run.split("=")[1]) + "\n")
    return "".join(sorted(rows)).encode()

def directory(path):
    require(path.is_dir() and not path.is_symlink(), f"missing or linked directory {path}")

def regular(path):
    require(path.is_file() and not path.is_symlink() and path.stat().st_nlink == 1,
            f"missing or linked file {path}")

directory(out)
write = sys.argv[2] == "--freeze"
if write:
    for seed in roots:
        path = out / f"{seed}.sha256"
        require(not path.exists() and not path.is_symlink(), f"refusing to replace {path}")
expected = {}
for seed, digest in roots.items():
    path = out / f"{seed}.sha256"
    if write:
        data = plan(seed)
    else:
        regular(path)
        data = path.read_bytes()
    require(sha(data) == digest, f"wrong Freeze 1 commitment for {seed}")
    if write:
        with path.open("xb") as f:
            f.write(data)
    expected[seed] = dict(row.split(" ", 1) for row in data.decode().splitlines())
    print(f"{seed} {len(expected[seed])} arms {digest}", flush=True)
if write:
    sys.exit(0)

def inspect(case, seed, folder):
    directory(folder)
    arms = {name.split("/")[1] for name in expected[seed] if name.startswith(case + "/")}
    require({p.name for p in folder.iterdir()} == arms, f"wrong arm set in {folder}")
    for arm in sorted(arms):
        path = folder / arm
        directory(path)
        files = set()
        for f in path.iterdir():
            regular(f)
            files.add(f.name)
        for name in ("inputs.json", "report.json", "events.sha256"):
            regular(path / name)
        raw = (path / "inputs.json").read_bytes()
        report = json.loads((path / "report.json").read_bytes())
        v = report["vegetation"]
        declared = {"report.json"} | {f["file"] for f in v["files"] + report["checkpoints"]}
        require(files == declared, f"unexpected or missing files in {path}: {sorted(files ^ declared)}")
        require(report["seed"] == seed and report["experiment"] == json.loads(raw)["experiment"]
                and commitment(raw, v["runDigest"]) == expected[seed][case + "/" + arm],
                f"opening diverges from Freeze 1 in {path}")

def repeat(case):
    a, b = (out / f"{case}-{label}" / "single" for label in ("first", "repeat"))
    names = {p.name for p in a.iterdir()}
    require(names == {p.name for p in b.iterdir()}, f"different replay file set for {case}")
    # Wall throughput is the only noncanonical report value. A verbatim
    # copy of the entire first run supplies no independent replay evidence.
    left, right = (json.loads((d / "report.json").read_bytes()) for d in (a, b))
    require(left != right, f"duplicate run including timing for {case}")
    for report in (left, right):
        report.pop("ticksPerSecond")
    require(left == right, f"report or final state diverged for {case}")
    for name in sorted(names - {"report.json"}):
        result = subprocess.run(["cmp", a / name, b / name])
        require(result.returncode == 0, f"replay diverged in {case}/{name}")

runs = [(case, 20261207, out / ("check-" + case)) for case in controls]
for case in forests:
    for label in ("first", "repeat", "held"):
        runs.append((case, 20261219 if label == "held" else 20261207, out / f"{case}-{label}"))
for run in runs:
    inspect(*run)
for case in forests:
    repeat(case)
for _, _, folder in runs:
    print(f"independently verifying {folder}", flush=True)
    result = subprocess.run([lab, "verify-vegetation", "-out", folder])
    require(result.returncode == 0, f"verification failed in {folder}")
print("Freeze 1 verified, including both independent repetitions and held-out forests")
PY
