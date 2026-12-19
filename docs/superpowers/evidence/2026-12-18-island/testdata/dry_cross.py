# dry_cross.py SEED...: dry summer noons by bed shape and soil; the tilled bed.
import csv, os, sys
from collections import defaultdict
S = os.environ.get("DRY_CSV", ".")  # the folder of dry-<seed>.csv
SOILS = {"grass": "grass/forest/meadow", "forest_floor": "grass/forest/meadow", "meadow_grass": "grass/forest/meadow",
         "autumn_floor": "grass/forest/meadow", "sand": "sand", "dune_sand": "sand"}
for seed in sys.argv[1:]:
    rows = list(csv.DictReader(open(f"{S}/dry-{seed}.csv")))
    ys, mats = defaultdict(set), defaultdict(set)
    for r in rows:
        k = (int(r["x"]) >> 2, int(r["z"]) >> 2)
        ys[k].add(int(r["y"])); mats[k].add(r["material"])
    def shape(r):
        k = (int(r["x"]) >> 2, int(r["z"]) >> 2); y = int(r["y"])
        if len(ys[k]) == 1:
            return "flat, one soil" if len(mats[k]) == 1 else "flat, two soils"
        return "step, upper" if y == max(ys[k]) else "step, lower" if y == min(ys[k]) else "step, middle"
    g = defaultdict(lambda: [0, 0, 0]); reg = defaultdict(lambda: [0, 0])
    for r in rows:
        n, low = int(r["judged"]), int(r["below200"])
        if n == 0:
            continue
        sh, so = shape(r), SOILS.get(r["material"], "other")
        x = g[(sh, so)]; x[0] += low; x[1] += n; x[2] += 1
        if sh == "flat, one soil" and so == "grass/forest/meadow":
            y = reg[r["region"]]; y[0] += low; y[1] += n
        if r["material"] == "tilled_soil":
            print(f"  {seed} tilled bed ({r['x']},{r['y']},{r['z']}): {sh}, dry {low} of {n} noons")
    print(f"== {seed}")
    for (sh, so), (low, n, beds) in sorted(g.items()):
        if beds >= 500:
            print(f"   {sh:<16} {so:<20} {100*low/n:5.1f}%  {beds}")
    print("   flat one-soil grass/forest/meadow by region:", {k: f"{100*v[0]/v[1]:.1f}%" for k, v in sorted(reg.items())})
