# gate_margins.py DIR...: the thinnest margin of each island gate criterion,
# read from the CSVs `worldlab verify-island -out DIR` wrote to
# DIR/island-verify. It reports; it judges nothing (verify-island's exit
# code is the verdict). Run with `python3 -I gate_margins.py <dirs>`.
import csv, json, os, sys

PERENNIALS = {"flora.apple", "flora.berry", "flora.birch", "flora.maple", "flora.oak",
              "flora.pine", "flora.plum", "flora.round", "flora.shrub"}


def rows(d, name):
    with open(os.path.join(d, "island-verify", name + ".csv"), newline="") as f:
        return list(csv.DictReader(f))


def pct(s):
    return float(s.rstrip("%").replace("+", ""))


def margins(d):
    out = {}
    summary = json.load(open(os.path.join(d, "island-verify", "summary.json")))
    out["passed"] = summary["passed"]
    out["criteria"] = {c["name"]: c["passed"] for c in summary["criteria"]}
    out["reported"] = {r["name"]: r["failures"] for r in summary["reported"]}
    out["finalHash"] = summary["finalHash"]
    out["bundleId"] = summary["bundleId"]

    # 2. climate: gated rows, and the reported summer drying share per region.
    cl = rows(d, "climate")
    out["climate gated rows failing"] = sum(1 for r in cl if r["role"] == "gated" and r["pass"] == "false")
    dry = [r for r in cl if r["criterion"] == "drying" and r["years"] == "2-3"]
    out["drying below 200 (worst region, years 2-3)"] = max((float(r["belowShare"]), r["region"], r["years"]) for r in dry) if dry else None

    # 3. species: living plus seeds on every daily sample; perennials living at each year's end.
    sp = rows(d, "species")
    daily = {}
    for r in sp:
        if r["measure"] == "daily sample":
            v = int(r["living"]) + int(r["seeds"])
            daily[r["species"]] = min(daily.get(r["species"], v), v)
    out["fewest living+seeds on a daily sample"] = min((v, s) for s, v in daily.items())
    ends = [(int(r["living"]), r["species"], r["sample"]) for r in sp
            if r["measure"] == "living at the end of the year" and r["species"] in PERENNIALS]
    out["fewest living perennials at a year's end"] = min(ends)

    # 6a. thriving: perennial adults at day 179 against day 119.
    ratios = [(int(r["adults"]) / int(r["referenceAdults"]), r["species"], r["adults"], r["referenceAdults"])
              for r in sp if r["measure"] == "perennial adults"]
    out["lowest perennial adults day 179 / day 119 (need >= 0.5)"] = min(ratios)

    # 4 and 6b. spring: germinations, spread and fruiting in years 2 and 3.
    sg = [r for r in rows(d, "spring") if r["year"] in ("2", "3")]
    pick = lambda m: min((float(r["value"]), r["species"], r["year"]) for r in sg if r["measure"] == m)
    out["fewest germinations on spring days 0-14"] = pick("germinations on spring days 0-14")
    out["shortest farthest-apart germinations (m, need >= 30)"] = pick("farthest germinations apart (m)")
    out["fewest soil steps with a fruiting plant"] = pick("soil steps with a fruiting plant")

    # 5. winter: gated death counts; reported annual, fungus and sprout losses.
    wi = rows(d, "winter")
    out["gated winter deaths"] = sum(int(r["value"]) for r in wi if r["gated"] == "true" and r["measure"] != "losses")
    for m in ("annual cold deaths", "fungus cold deaths", "awake perennial sprouts starved outside winter",
              "perennials starved past the sprout stage", "heat deaths"):
        out[m + " (reported, years 1/2/3)"] = "/".join(r["value"] for r in wi if r["measure"] == m)

    # 7. flooding: the widest gated sample and the longest run.
    fl = rows(d, "flooding")
    gated = [r for r in fl if r["measure"] == "flooded beds" and r["gated"] == "true"]
    worst = max(gated, key=lambda r: int(r["flooded"]))
    out["most flooded beds on a sample, years 2-3 (need <= 1% of counted)"] = (
        int(worst["flooded"]), "of " + worst["counted"], "day " + worst["day"], worst["instant"])
    for r in fl:
        if r["measure"].startswith("longest flooded run"):
            out["longest flooded run, years 2-3 (samples, 3 a day)"] = (int(r["flooded"]), "ends day " + r["day"], r["instant"])
        if r["measure"].startswith("counted beds flooded more than"):
            out["beds flooded more than 15 days"] = int(r["flooded"])

    # 8. stocks: the widest change of each kind.
    st = rows(d, "stocks")
    for m in ("year-mean groundwater (mL)", "year-mean soil water (mL)", "soil nutrients"):
        changes = [(abs(pct(r["change"])), r["change"], r["subject"]) for r in st if r["measure"] == m]
        out[m + ", widest change (need within 10%)"] = max(changes)[1:] if changes else None
    lv = [(abs(float(r["change"].split()[0])), r["change"], r["subject"]) for r in st if r["measure"] == "year-mean level (mm)"]
    out["named body level, widest change (need within 50 mm)"] = max(lv)[1:]

    # 9. repeat.
    rp = rows(d, "repeat")
    out["days replayed and matched"] = sum(1 for r in rp if r["replayMatched"] == "true")
    if any(r["repeatHash"] for r in rp):
        out["days equal to the repeat"] = sum(1 for r in rp if r["repeatEqual"] == "true")
    return out


for d in sys.argv[1:]:
    print("==", os.path.basename(d.rstrip("/")))
    for k, v in margins(d).items():
        print(f"  {k}: {v}")
