# dry_analyze.py REPO SEED...: break down the island's dry summer noons.
import csv, json, math, os, sys
from collections import defaultdict

repo, seeds = sys.argv[1], sys.argv[2:]
S = os.environ.get("DRY_CSV", ".")  # the folder of dry-<seed>.csv
sites = json.load(open(os.path.join(repo, "assets/source/terrain/island-sites.json")))
man = json.load(open(os.path.join(repo, "worlds/island/manifest.json")))
vol = man["blocks"]["volume"]
depth_mm = {pr["material"]: pr["capacityMm"] for pr in man["soil"]["profiles"]}
ox, oy, oz, bm = vol["origin"]["x"], vol["origin"]["y"], vol["origin"]["z"], vol["blockMeters"]


def place(xm, zm):
    best = None
    for s in sites:
        d = math.hypot(xm - s["x"], zm - s["z"])
        if d <= s["r"] + 6 and (best is None or d - s["r"] < best[0]):
            best = (d - s["r"], s["id"])
    return best[1] if best else "elsewhere"


def table(title, groups, total_low, total_all, top=12):
    print(f"\n  {title}: group, share of all dry bed-noons, dry share within group, beds judged")
    rows = sorted(groups.items(), key=lambda kv: -kv[1][0])
    for k, (low, all_, beds) in rows[:top]:
        print(f"    {str(k):<22} {100*low/max(1,total_low):5.1f}%   {100*low/max(1,all_):5.1f}%   {beds}")


agg = {}
for seed in seeds:
    rows = list(csv.DictReader(open(f"{S}/dry-{seed}.csv")))
    by = {k: defaultdict(lambda: [0, 0, 0]) for k in ("region", "material", "depth", "zoneCols", "height", "place", "plant", "always")}
    tl = ta = 0
    for r in rows:
        n, low = int(r["judged"]), int(r["below200"])
        if n == 0:
            continue
        xm, zm = ox + (int(r["x"]) + 0.5) * bm, oz + (int(r["z"]) + 0.5) * bm
        ym = oy + (int(r["y"]) + 1) * bm
        dm = depth_mm[r["material"]]
        cols = round(int(r["capML"]) / (bm * bm * 1000 * dm))
        cols = "16 (whole patch)" if cols == 16 else "9-15" if cols >= 9 else "4-8" if cols >= 4 else "1-3"
        keys = {
            "region": r["region"],
            "material": r["material"],
            "depth": f"{dm} mm",
            "zoneCols": cols,
            "height": f"{int(ym // 2) * 2:>3}-{int(ym // 2) * 2 + 2} m",
            "place": place(xm, zm),
            "plant": "plant on bed" if int(r["plantNoons"]) else "no plant",
            "always": "dry every noon" if low == n else ("never dry" if low == 0 else "sometimes dry"),
        }
        for k, v in keys.items():
            g = by[k][v]
            g[0] += low; g[1] += n; g[2] += 1
        tl += low; ta += n
    agg[seed] = (tl, ta, by)
    print(f"== {seed}: {tl} of {ta} judged bed-noons below 200‰ ({100*tl/ta:.1f}%), {len(rows)} beds")
    # Cross-check against verify-island's own drying rows (years 2-3).
    vrows = [x for x in csv.DictReader(open(os.path.expanduser(os.environ.get("DRY_REC", "~/symbios-lab/island/c3-{seed}").format(seed=seed) + "/island-verify/climate.csv")))
             if x["criterion"] == "drying" and x["years"] == "2-3"]
    for v in vrows:
        g = by["region"][v["region"]]
        ok = (g[0], g[1]) == (int(v["below200"]), int(v["bedDays"]))
        print(f"  check {v['region']}: probe {g[0]}/{g[1]}, verify-island {v['below200']}/{v['bedDays']} {'same' if ok else 'DIFFERENT'}")
    for k in ("material", "depth", "zoneCols", "height", "place", "plant", "always"):
        table(k, by[k], tl, ta)

# A coarse map for the first seed: share of dry noons per 8 m tile.
seed = seeds[0]
rows = list(csv.DictReader(open(f"{S}/dry-{seed}.csv")))
tile = 8
grid = defaultdict(lambda: [0, 0])
for r in rows:
    n = int(r["judged"])
    if n == 0:
        continue
    xm, zm = ox + (int(r["x"]) + 0.5) * bm, oz + (int(r["z"]) + 0.5) * bm
    g = grid[(int((xm - ox) // tile), int((zm - oz) // tile))]
    g[0] += int(r["below200"]); g[1] += n
print(f"\nMap of {seed}: share of judged noons below 200‰ per {tile} m tile, north (-z) up, west left.")
print("  ' ' no judged bed, '.' <5%, ':' 5-20%, 'o' 20-50%, '#' >=50%")
nx = int(vol["size"]["x"] * bm // tile)
for j in range(int(vol["size"]["z"] * bm // tile)):
    line = ""
    for i in range(nx):
        g = grid.get((i, j))
        if not g or g[1] == 0:
            line += " "
            continue
        s = g[0] / g[1]
        line += "." if s < 0.05 else ":" if s < 0.2 else "o" if s < 0.5 else "#"
    print("  " + line)
