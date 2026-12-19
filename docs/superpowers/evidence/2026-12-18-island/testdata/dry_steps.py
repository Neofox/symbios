# dry_steps.py SEED...: dry summer noons by the shape of the bed's 4x4 soil patch.
import csv, os, sys
from collections import defaultdict
S = os.environ.get("DRY_CSV", ".")  # the folder of dry-<seed>.csv
for seed in sys.argv[1:]:
    rows = list(csv.DictReader(open(f"{S}/dry-{seed}.csv")))
    ys, mats = defaultdict(set), defaultdict(set)
    for r in rows:
        k = (int(r["x"]) >> 2, int(r["z"]) >> 2)
        ys[k].add(int(r["y"])); mats[k].add(r["material"])
    g = defaultdict(lambda: [0, 0, 0]); tl = 0
    for r in rows:
        n, low = int(r["judged"]), int(r["below200"])
        if n == 0:
            continue
        k = (int(r["x"]) >> 2, int(r["z"]) >> 2); y = int(r["y"])
        if len(ys[k]) == 1:
            cls = "flat patch, one soil" if len(mats[k]) == 1 else "flat patch, soil edge"
        elif y == max(ys[k]):
            cls = "stepped patch, upper bed"
        elif y == min(ys[k]):
            cls = "stepped patch, lower bed"
        else:
            cls = "stepped patch, middle bed"
        x = g[cls]; x[0] += low; x[1] += n; x[2] += 1; tl += low
    print(f"== {seed}: share of all dry bed-noons, dry share within group, beds")
    for c, (low, n, beds) in sorted(g.items(), key=lambda kv: -kv[1][0]):
        print(f"   {c:<28} {100*low/tl:5.1f}%  {100*low/n:5.1f}%  {beds}")
