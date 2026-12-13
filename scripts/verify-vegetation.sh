#!/usr/bin/env bash
# Run from the checkout root. --freeze writes only precommitted opening
# manifests. --csv-dir exports all independent daily tables to a new directory.
# Verification never runs a binary supplied by the results folder.
set -euo pipefail
if ! { [[ $# == 1 && $1 != --* ]] || [[ $# == 2 && $1 == --freeze ]] ||
       [[ $# == 3 && $1 == --csv-dir ]]; }; then
  echo "usage: bash scripts/verify-vegetation.sh [--freeze | --csv-dir NEW_DIR] DIR" >&2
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
# Freeze 2 at 3a4b095. SHA-256 over sorted case/arm, input, run, region rows.
control_seed, held_seed = 20261208, 20261220
roots = {
    control_seed: "aa3ba91a5067354d3666a6e5a9179cc69ac24e4397047894556e0d79c52a874f",
    held_seed: "9f30b5ba709c7e2709bcda56ea5a1f3ecad56260afbb007dc8435b61d4f8fece",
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
    for case in (controls if seed == control_seed else []) + forests:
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
    require(sha(data) == digest, f"wrong Freeze 2 commitment for {seed}")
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
                f"opening diverges from Freeze 2 in {path}")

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

runs = [(case, control_seed, out / ("check-" + case)) for case in controls]
for case in forests:
    for label in ("first", "repeat", "held"):
        runs.append((case, held_seed if label == "held" else control_seed, out / f"{case}-{label}"))
for run in runs:
    inspect(*run)
for case in forests:
    repeat(case)
csv = None
if sys.argv[2] == "--csv-dir":
    csv = Path(sys.argv[3])
    require(not csv.exists() and not csv.is_symlink(), f"refusing to replace {csv}")
    csv.mkdir()
# Input and repetition checks above must pass before inspecting the trials.
# A failed ecological comparison must not hide the other forest or held seed.
failed = []
for _, _, folder in runs:
    print(f"independently verifying {folder}", flush=True)
    args = [lab, "verify-vegetation", "-out", folder]
    if csv is not None:
        args += ["-csv", csv / (folder.name + ".csv")]
    if subprocess.run(args).returncode:
        failed.append(folder.name)
require(not failed, f"verification failed in {', '.join(failed)}")
print("Freeze 2 verified, including both independent repetitions and held-out forests")
PY
