#!/usr/bin/env python3
"""Build the W6 action index (docs/.../2026-12-15-w6/chains.csv) from a
recorded workshop trial.

usage: make_index.py TRIAL_DIR COMMANDS_JSONL CHAIN_INDEX CHAIN_COMMANDS_JSONL > chains.csv

Every column but the first comes from the trial: actions.csv (ticks,
event range, inventory change, slots, light, created and harvested IDs),
sources.csv (payments), lineage.csv (the sown recruits' origins) and its
own 14-row chains.csv (the recorder's verdict per chain).

The first column, the chain that an action principally demonstrates, is an
editorial grouping. It is carried over from an earlier index
(CHAIN_INDEX, with its commands CHAIN_COMMANDS_JSONL) by aligning the two
routes on each command's action signature (difflib's longest matching
blocks, then any action that occurs exactly once in each route). A command
with no counterpart (a walk, or an extra wait or sleep in a loop) takes
the chain of the next aligned command.
"""
import csv
import difflib
import json
import sys

WILD = {"material.mushroom", "material.herb", "seed.flax", "seed.wheat", "material.flax_fibre", "material.wheat"}
HEADER = "chain observed command submitted completed seqFirst seqLast plantedOwner origin slots capacity kind recipe station load created owner delta paidBy lightPermille daylight".split()


def rows(path):
    with open(path, newline="") as f:
        return list(csv.DictReader(f))


def commands(path):
    out = []
    with open(path) as f:
        for line in f:
            if line.strip():
                out.append(json.loads(line))
    return out


def signature(entry):
    a = entry["command"]["action"]
    kind = a["kind"]
    detail = a.get("recipeId") or a.get("itemType") or ""
    if kind == "craft" and a.get("collectLoadId"):
        detail += ":collect"
    if kind == "gather" and a.get("source"):
        detail = "source"
    return kind + " " + detail


def chains_by_alignment(new, old, old_chain):
    a = [signature(e) for e in old]
    b = [signature(e) for e in new]
    chain = [None] * len(new)
    m = difflib.SequenceMatcher(a=a, b=b, autojunk=False)
    used = set()
    for block in m.get_matching_blocks():
        for k in range(block.size):
            chain[block.b + k] = old_chain[old[block.a + k]["command"]["commandId"]]
            used.add(block.a + k)
    # A reordered action that occurs once in each route keeps its chain.
    for i, sig in enumerate(b):
        if chain[i] is None and b.count(sig) == 1 and a.count(sig) == 1 and a.index(sig) not in used:
            chain[i] = old_chain[old[a.index(sig)]["command"]["commandId"]]
            used.add(a.index(sig))
    following = None
    for i in range(len(new) - 1, -1, -1):
        if chain[i] is None:
            if following is None:
                raise SystemExit(f"no aligned command after {new[i]['command']['commandId']}")
            chain[i] = following
        following = chain[i]
    return chain


def main():
    trial, new_path, old_index, old_path = sys.argv[1:5]
    new = commands(new_path)
    old = commands(old_path)
    old_chain = {r["command"]: r["chain"] for r in rows(old_index)}
    chain = chains_by_alignment(new, old, old_chain)

    actions = {r["command"]: r for r in rows(f"{trial}/actions.csv")}
    paid = {}
    for r in rows(f"{trial}/sources.csv"):
        source = r["sourceCommand"] or "opening"
        paid.setdefault(r["command"], []).append(f"{source} {r['item']} x{r['quantity']}")
    recruits = {}
    for r in rows(f"{trial}/lineage.csv"):
        if r["cause"] == "clear":
            recruits[(r["owner"], r["tick"])] = r["origin"]
    verdict = {r["chain"]: r["observed"] for r in rows(f"{trial}/chains.csv")}

    w = csv.writer(sys.stdout, lineterminator="\n")
    w.writerow(HEADER)
    for i, entry in enumerate(new):
        cid = entry["command"]["commandId"]
        a = actions[cid]
        delta = a["delta"].removeprefix("map[").removesuffix("]")
        items = {d.rsplit(":", 1)[0] for d in delta.split()}
        planted, origin = "", ""
        if (a["owner"], a["completed"]) in recruits:
            planted, origin = a["owner"], recruits[(a["owner"], a["completed"])]
        elif a["owner"] and items & WILD:
            origin = "wild"
        w.writerow([chain[i], verdict[chain[i]], cid, a["submitted"], a["completed"], a["seqFirst"], a["seqLast"],
                    planted, origin, a["slots"], a["capacity"], a["kind"], a["recipe"], a["station"], a["load"],
                    a["created"], a["owner"], delta, " + ".join(paid.get(cid, [])), a["lightPermille"], a["daylight"]])


if __name__ == "__main__":
    main()
