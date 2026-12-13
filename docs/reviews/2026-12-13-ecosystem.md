# W4 persistence over twenty years

13 December 2026 · Go simulation at `607044de5562936dbf75e7a40a1ad936dba10735` · protocol 6.0.0

**Hold W5 geology.** All five basins lost every living tree and viable tree seed. Four lost all vegetation. Even away from basin flooding, both groves lost every living oak. Growth and stress use different measures of nutrient supply. One isolated oak accumulated biomass at zero condition and died of nutrient stress with substantial reserves. That warrants a focused W4 correction and renewed validation against the [world-first diversity goal](../superpowers/plans/2026-12-10-world-first.md). The [frozen three-year result](../superpowers/plans/2026-12-12-world-4-vegetation.md#release-decision) stands. These longer runs are exploratory.

## What survived

All five basins began with seven birches, seven pines, five shrubs, two carrots and no seeds. Nothing was planted or cleared. No rain overrides or immigration were added. Year 3 and year 10 count living trees. Loss times are elapsed years when the last living plant **and** the last viable seed of the indicated group were gone. A brief gap in living stems can end in germination.

| Seed | Trees at 3 | Trees at 10 | Tree stock gone | All stock gone | Living plants / seeds at 20 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 20261207 | 5 | 2 | 12.02 | — | 2 shrubs / 2 shrub seeds |
| 20261208 · Freeze 2 first | 7 | 0 | 9.25 | 17.83 | 0 / 0 |
| 20261211 | 9 | 3 | 17.37 | 17.64 | 0 / 0 |
| 20261219 | 1 | 0 | 5.29 | 12.05 | 0 / 0 |
| 20261220 · Freeze 2 held | 5 | 0 | 8.20 | 13.50 | 0 / 0 |

Pine in 20261211 was the last tree species to disappear. It returned once from seed after a gap. Its last stem died at tick 417,243,000. The last seed expired at 450,111,000. In 20261219, two shrub seeds remained after year 12 despite zero living plants. Counting only stems would give an early extinction date.

The grove comparison used `grove/both` with the original two opening clears at ticks 81 and 181, mature parents, a seed bank and an outlet. Nothing intervened afterwards. At year 10 there were 140 shrubs and 200 shrub seeds in 20261208, 145 and 206 in 20261220. The latter lost its last oak seed at tick 165,471,000. In 20261208 six viable oak seeds remained. A separate continuation to year 12 recorded four expiries at tick 261,474,000 and two at 276,114,000, with no oak germination. The final hash at tick 311,040,181 was `e12c21d86ab3d2f56146ab7d30635a9ae8cd3c9e743b45e97ab3a8acaf7121b3`.

These are known seeds, including the previously held run. Changing a seed changes both weather and dispersal. The groves differ in species, terrain and density as well as drainage. The two **archived three-year** island histories sustained seven species, with zero birch or pine deaths attributed to nutrients. Island grass starts at 50 nutrient units per support against the field garden's 7. The island was not extended here. Neither its persistence nor its collapse over twenty years follows from these trials. No fresh validation seeds were consumed.

## Why the basins failed

1. **Few places remain dry and accessible.** At every year end from 3 through 20 in every basin, 1,092 of 1,458 soil supports were under at least 125 mm of water. All lay at block y ≤ 6. Of 366 higher supports, terrain or the boundary alone blocked 98 of the 2 × 2 sprout footprints at the first layer. The remaining 268 are an upper bound before vegetation, canopy and competition. These are snapshots.
2. **Seeds arrived, then recruits died.** The two Freeze 2 basins dispersed 120 and 116 tree seeds through year 3. Each banked 72 after off-map losses (39 each) and placement losses (9 and 5). Of these, 23 and 16 germinated. Daily observations found 16 and 11 descendants beyond sprout by day 120, of which only 3 and 1 were still established that day. Only shrub met the two-year-end establishment test. Of the 11 pine seeds left in the held basin on day 180, ten were submerged and one blocked by terrain. All were gone by day 210.
3. **The local gap and the whole forest have different constraints.** In the first run, the [one birch seed in the gap](../superpowers/plans/2026-12-12-world-4-calibration.md#freeze-2-basins) lost all 5,816 opportunities to overlapping shrub footprints. In the held run the gap recovered. Across the [25 earlier stand comparisons](../superpowers/evidence/2026-12-13-w4-basins.csv), 12 of 15 succession misses still had five consecutive days of tree majority outside the required sequence. Across those same stands, none of the 311 lowland tree recruits observed past sprout by day 120 survived to that census (296 flood, 12 shade, 3 nutrients). Of 191 higher recruits, 131 survived (57 losses to nutrients, 3 to shade). The 25 runs reuse five seeds.
4. **Nutrients accumulate out of reach.** Each basin started with 10,750 units across soil, vegetation, seed and litter, 2,826 at y ≥ 7. By year 20 the whole map still held 9,984–10,209, but the high ground held only 1,299–1,814. For 20261208, 2,826 + 13 arriving in seeds − 489 leaving for lower ground − 536 leaving the map = 1,814. The same balance closes each year in all five runs. Fertility persisted in the landscape even as usable patches emptied.

## Why an oak died alone

The 244 natural basin tree deaths ended under nutrient stress (151), flood (84) or shade (9). All 54 natural grove oak deaths ended under nutrient stress. Four scripted clears are separate. At the daily checkpoint immediately before **each of those 205 nutrient deaths**, local soil and condition were zero, while the free reserve was positive (2–183). In 137 cases, the tree was the only living occupant of its zone at that observation. At death, 200 of 205 transfers exceeded even the maximum nutrient cost of all products held at any single stage. A terminal factor alone cannot explain the preceding history.

In the 20261208 grove, replaying days 547–569 reproduced the day-569 hash. Oak `scn_001110` at (5, 4, 5) was alone in its zone through its last living sample.

| Moment | What the records show |
| --- | --- |
| Day 547 | 13 units in soil, 71 free inside the oak and 27 in products. |
| Tick 238,950,000 | The oak took the final unit. Condition was 1,000‰. |
| Tick 238,953,000 | Demand rounded to zero. Empty soil reduced condition to 990‰. |
| Tick 239,250,000 | Condition reached zero. |
| Days 554 → 557 | Condition stayed zero. Free reserve stayed 84. Stem biomass rose 772 → 815 and stage progress rose 839 → 959‰. |
| Tick 240,978,000 | The oak withered and transferred 111 nutrient units and 887 mass units to litter. |

Of 676 consecutive nutrient-limited updates **including the death update**, 667 requested zero whole units. Three rules combine to produce this pattern.

- [Allocation](../../internal/world/allocation.go) derives demand from stage and activity independently of stored nutrients. Each grant increases the free reserve. Products are charged separately.
- [Root condition](../../internal/world/roots.go) penalizes an empty opening soil sample even between whole-unit requests. Nutrient stress can take precedence over shade.
- [Productivity](../../internal/world/growth.go) treats zero integer demand as fully supplied. With adequate light and water, production and progress can continue until the zero-condition timer expires.

The implementation explicitly encodes these choices. The mismatch concerns the ecological meaning of supply across those rules. Resource accounting and replay remained intact.

## Short causal checks

Two independent diagnostic builds resumed the last oak in each grove for **53 days** (547–600 and 297–350). A third build ran the unchanged controls. Each started from the same verified checkpoint for that seed. Only one rule changed at a time for **all plants**. Neither comparison changed soil, survival timers, weather, species profiles or the seed bank directly. All six continuations balanced mass, water and nutrients at 7,633 observation points each. Both control hashes matched the original endpoints.

| Rule | Final living oaks, 08 / 20 | Final focal soil, 08 / 20 | New oak germinations |
| --- | --- | --- | --- |
| Unchanged | 0 / 0 | 82 / 125 | 0 |
| Limit new demand to room for one set of all listed yields, less free reserve | 1 / 1 | 35 / 24 | 0 |
| Apply nutrient stress only on an unmet integer request | 1 / 1 | 1 / 7 | 0 |

The demand probe applied `min(request, max(0, sum(quantity × nutrientCost across all yields) − freeReserve))` after computing fractional carry. The stress probe removed only the empty-soil clause from `rootRecord.limit`. Both changed the outcome within the window. In the stress probe, one tree lived through 5,078 updates with empty post-grant soil. Integer rounding can mask scarcity. Neither probe demonstrated recruitment. Changed competitors and later random draws also matter. Neither build is a recommended production change.

## Next decision

1. Test one isolated resource budget under fixed light and water. Cross empty and fertile soil with low and high free reserves. Check fractional demand at different step boundaries, true exhaustion, recovery, crop debits, competition, decay, restart and conservation. Decide which reserves can support growth and make stress and growth agree on available supply.
2. Repeat from tick zero on the known seeds. Separate terrain constraints from nutrition. Measure births, parent overlap, seed expiry, tree and pioneer shares and local nutrient returns. Keep legitimate local extinction possible. No forced planting, mortality exemptions, guaranteed succession or relaxed thresholds.
3. Before a new release claim, freeze the revised law and version boundary, rerun the original controls and compare both landscapes, including a longer island run. Keep unseen seeds for validation. Revisit W5 once persistence and diversity have credible evidence.

## Evidence and checks

One year is 60 days of 432,000 ticks. Five-minute samples are 3,000 ticks apart. The long runs changed only the duration in temporary Go build overlays. The simulation, founders, cadence and thresholds in the checkout are unchanged.

- [The run index](../superpowers/evidence/2026-12-13-resilience/runs.csv) covers 3,110,400,362 ticks, 8,415 checkpoints and 302,694 daily rows. Each extended arm passed [verifyArm](../../cmd/worldlab/vegetation_verify.go) with reconstructed inputs, sample and transfer checks, checkpoint validation and final hash checks. The daily SHA-256 is over headerless verifier output. All reported residuals and capacity denials were zero. The extended arms were kept out of the three-year release scoring matrix. Concurrent runs took 1,078–1,095 seconds per basin and 469–482 seconds per grove. Timings depend on machine load.
- [The yearly census](../superpowers/evidence/2026-12-13-resilience/annual.csv) gives year-end stocks and flows since the prior year. Year zero is the untouched opening. `Established` counts living offspring past sprout with a known parent. `richness` counts living species, `speciesWithStock` includes dormant ones. `high` refers to y ≥ 7. `inbound` and `outbound` are successful seed movements across that boundary. `offMapHigh` is separate. Counts and biomass from checkpoints and receipts matched 625 annual species observations from the independent daily tables. Grove census ticks precede the corresponding day-end verifier rows by 181 ticks. The grove census starts before the two clears. The first verifier row follows both clears, so the comparison excludes year zero for the two groves.
- [The species ledger](../superpowers/evidence/2026-12-13-resilience/fates.csv) groups same-tick receipts before counting losses. `recoveries` counts a return from zero stems. A blank loss tick means the corresponding stock remains at the horizon. Grove rows stop at ten years. The continuation is separate.
- [The mortality table](../superpowers/evidence/2026-12-13-resilience/roots.csv) joins terminal nutrient receipts to the immediately preceding daily checkpoint. Group living occupants by 4 × 4 patch and bed elevation in these layouts. `transferred` is at death, `maxPrepaid` is the largest per-stage product cost. Other plant and soil measurements are from `priorDay`.

The first three years matched 727 original checkpoint states and all 21 file prefixes across the two original basins and the 20261208 grove. The files were causes, owners, occupancy, samples, population, budgets and transfers. Input schedules differ only in duration and comparison ticks. Resuming the two basins for years 3→4 and 10→11 matched all 244 daily state comparisons including the starting checkpoints. The older three-year comparison separately checked 5,068 checkpoint digests across 28 histories, including the repeat.

### Reproduce the long runs

Run from the repository root in the pinned mise environment with Python 3 and about 30 GB of free space. This sequential version uses a fresh temporary directory and leaves the original three-year command intact. The overlays change only the first matching duration branch. Keep the path printed at the end.

```sh
set -eu
export X="$(mktemp -d)"
python3 - <<'PY'
from pathlib import Path
import json, os
x = Path(os.environ['X'])
case = Path('cmd/worldlab/vegetation_cases.go').resolve()
source = case.read_text()
for name, before, after in [
    ('duration', 'case "forest-island", "forest-basins":',
     'case "forest-basins":\n\t\treturn []string{"single"}, 1200 * gardenDay\n\tcase "forest-island":'),
    ('grove', '180*gardenDay + 181', '600*gardenDay + 181'),
]:
    assert before in source
    target = x / (name + '.go')
    target.write_text(source.replace(before, after, 1))
    (x / (name + '.json')).write_text(json.dumps({'Replace': {str(case): str(target)}}))
PY
go build -overlay="$X/duration.json" -o "$X/basin20" ./cmd/worldlab
go build -overlay="$X/grove.json" -o "$X/grove10" ./cmd/worldlab
for seed in 20261207 20261208 20261211 20261219 20261220; do
  GOMAXPROCS=2 "$X/basin20" vegetation -case forest-basins -seed "$seed" -out "$X/$seed"
done
for seed in 20261208 20261220; do
  GOMAXPROCS=2 "$X/grove10" vegetation -case grove -arm both -seed "$seed" -out "$X/grove-$seed"
done
echo "$X"
```

Compare identities and endpoints to this record from the same shell. This quick comparison assumes trusted local exports. The fuller checks above also validated the contents.

```sh
python3 - <<'PY'
import csv, json, os
from pathlib import Path
for row in csv.DictReader(open('docs/superpowers/evidence/2026-12-13-resilience/runs.csv')):
    folder = ('grove-' if row['case']=='grove' else '') + row['seed']
    report = json.loads((Path(os.environ['X']) / folder / row['arm'] / 'report.json').read_text())
    v = report['vegetation']
    assert report['passed'] and v['complete'] and not report.get('firstViolation')
    assert report['finalHash'] == row['finalHash']
    assert all(v[k] == row[k] for k in ('inputDigest', 'runDigest', 'eventDigest'))
    print(folder, 'matched')
PY
```

### Verification log

- `pnpm install --frozen-lockfile`, `go mod download` and `go test ./cmd/worldlab` passed. The isolated package run took 49.515 s.
- `GOFLAGS=-v make db-test` passed 126 top-level tests with no skips on disposable PostgreSQL 18. `make ci` passed with that database configured, including Go tests, generated checks, type checks, 491 contract tests, 63 Mind tests, 561 web tests and the rule-based smoke test including restart. No live model calls.
- The temporary overlays ran `TestDiagnosticRecord` on each arm, `TestBasinContinuation` twice (early and late), `TestIsolatedOak`, `TestGroveDormancy` and `TestMechanism` in all three builds. The initial dormancy observer missed offset samples. Rerunning with both daily phases captured all 241 observations and the same endpoint hash. Six census tests and five receipt tests passed.
- `mise exec -- sh docs/wiki/run.sh build` passed with the existing bundle-size warning. The browser check compared all 105 basin snapshots by keyboard and checked layouts at 320, 390 and 1,350 px.
