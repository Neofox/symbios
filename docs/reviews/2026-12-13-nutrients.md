# W4.1 nutrient reserves and forest recovery

13 December 2026

This study used liquid law 4 at `ddc7690`. See the [transport and drainage follow-up](2026-12-13-transport.md) for liquid law 5 and the new recovery boundary.

**The nutrient inconsistency is fixed. The W4 release gate remains open.** Both groves kept living oaks. All five basins retained trees for twenty years and met the three-year stand-wide establishment and diversity requirements. Four missed local succession, and accessible nutrients continued to decline. [Compare the trajectories](../wiki/lab.md#what-survives-twenty-years).

## What changed

The [earlier study](2026-12-13-ecosystem.md#why-an-oak-died-alone) found an oak with 84 units free, growing at zero condition while it died of nutrient stress. No soil withdrawal was due on most of those steps. The new [law](../superpowers/specs/2026-12-13-world-4-1-nutrients.md) uses the same reading for stress, biomass production and entry into the next productive stage. An empty bed alone no longer condemns a stocked plant. When the bed and reserve are both empty, a nutrient-requiring stage cannot produce between integer requests.

1. [Root allocation](../../internal/world/allocation.go) applies the existing daily rate and fractional carry, then requests only what fits. The [reserve limit](../../internal/world/species.go) allows a peak day of uptake and the largest single live stage’s set of yields. Founders retain any opening surplus. A full plant stops competing for nutrients. Water still has its own allocation.
2. [Supply](../../internal/world/roots.go) for a nonzero request is the fraction of that **capped request** covered by the free reserve plus the grant, up to 1,000‰. This describes one allocation interval. Even on very short custom days, discarded requests never build a debt. Zero-rate stages need no nutrients. Prepaid yields cannot buffer a shortfall.
3. [Maintenance](../../internal/world/growth.go) returns whole units from free reserve into local litter. Per unit of paid maintenance the return rate is the stage’s daily nutrient uptake divided by species daily production. This is a modeling choice using the existing rates. The remainder carries across stages. The rate is zero for a species without production. A whole unit unavailable for return creates no debt. Decay precedes new litter deposits and follows root allocation, so new returns cannot be taken up immediately. Crop payments and age, fruit-window and mortality clocks continue as before.

Two review findings also have regression tests. A damaged save could put a recruit in air or on a disallowed material. Recovery now checks the actual rooting face. A same-tick clear could make World Lab miss a removed owner’s withdrawals. The fixture lost 100 mL and two nutrient units from the reading while the world balances remained correct. The lab now retains the debits through the end of that tick.

**Save boundary.** Start a fresh store for W4.1. Private format 12 adds the turnover remainder. The schedule uses soil law 3 and vegetation law 2. Keep W4 format 11 stores with their original runtime and bundle. Protocol 6.0.0, block format 2 and all species, soil, terrain, climate, comparison rules and seeds are unchanged.

## Matched experiments

The simulation build uses the law committed in `c173c31`. Two subsequent fixes in `93c17bb` and `97e7f52` tighten recovery and same-tick lab observations. Neither changes the ecological rules. The original W4 study is the baseline. Each landscape starts again at tick zero. Seeds are all previously observed. A seed selects both climate and dispersal. Changing which plants live and reproduce can change subsequent draws.

### Three years in the basins

In 20261208 and 20261220 only shrub met the sustained establishment test under W4. Under W4.1 each had three established birch descendants by day 120 and respectively three and four at day 180. Both birch and shrub had overlapping generations. Birch, pine and shrub each contributed at least 5% of biomass on at least 30 days in year three. These are stand-wide results.

The [scoring rules](../../cmd/worldlab/vegetation_verify_gates.go) separately require a pioneer by day 30, a tree by day 90, ten consecutive days with at least 16 tree-covered faces and a new crown by day 150, and a five-day pioneer majority followed by a five-day tree majority. Majority uses living biomass in the 64-face gap. A canopy can cover the gap while rooted biomass there is still mostly shrub.

- **20261208** had 16 shrub germinations in the gap and zero tree seed arrivals there. The pioneer majority was established by day 13. The lack of propagules differs from the one blocked birch seed in W4.
- **20261220** had six successful tree seed arrivals, three germinations, one death by flood and two seed expiries in the gap. The first tree appeared at tick 12,963,000 and sustained canopy qualified on day 141. At day 180, trees accounted for 624 of 1,517 biomass units, or 41%. They did not hold a majority on any of the daily observations after pioneer dominance.

Both original gaps had 32 flooded faces at day 180. Neither comparison warrants guaranteeing a seed landing, clearing competing shrubs or changing the requested time window.

### What the five gaps show

All five basins sustained two established species and three qualifying biomass shares. **Only 20261219 passed all three-year requirements.** The [gap ledger](../superpowers/evidence/2026-12-13-w41/gaps.csv) separates arrivals, germinations, deaths and timing. A dash means the window never completed in the first 180 days.

| Seed | Tree seeds landed | Trees germinated | Pioneer majority by day | Canopy by day | Tree majority by day | Observation |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 20261207 | 2 | 1 | 29 | — | — | The only birch recruit rooted at elevation 6 and died in a flood on day 49. |
| 20261208 | 0 | 0 | 13 | — | — | No successful tree seed arrival. |
| 20261211 | 2 | 0 | 7 | — | — | Both birch seeds reached elevation 6 on day 148, past the day-90 recruitment deadline. |
| 20261219 | 5 | 1 | 7 | 67 | 67 | A birch rooted at elevation 7 on day 27 and later released seed into the gap. |
| 20261220 | 6 | 3 | 14 | 141 | — | The first recruit flooded. The next two arrived as sprouts on days 117 and 174. |

Days in the observations column are elapsed whole days. All five gaps ended half flooded. The five tree recruits in the gaps incurred two flood deaths and **zero nutrient deaths** through year three. The same nutrient rules allowed a single early recruit to dominate one gap and several later recruits to coexist with shrub in another. Seed delivery, arrival time and elevation matter before long-term nutrition becomes limiting.

**Delayed recovery was real and sometimes temporary.** Leaving the runs alone, tree majority first lasted five days on day 188 in 20261220, day 348 in 20261208 and day 352 in 20261211. The last two then held majorities for stretches of 410 and 507 days respectively. At year twenty only 20261219 and 20261220 still had living mass rooted in the gap. In 20261207 no further tree seed landed there after year one. The twenty-year rows are diagnostic and have no release score.

### Controls and island

All 130 original arms passed their case comparisons. The [short-run index](../superpowers/evidence/2026-12-13-w41/checks.csv) includes 4 lineage, 9 competition, 7 geometry, 105 product and 5 grove arms, plus 3 scale arms, 5 basins and the island pilot. The verifier exit is per case, repeated for each arm. The three scale arms passed with 594 visits on the sparse map and 9,504 on each dense map. All 130 control inputs matched their W4 counterparts except for the two law versions. The frozen archive stays bound to its original inputs.

On the installed island, all 432 independently computed daily rows through day 15 matched the W4 archive for 20261208 byte for byte. The island began with 1,236 living plants. It ended that season with 2,086 living plants across nine species, 497 seeds and 413,663 living mass units. The pilot completed 6,480,000 ticks with 16 verified checkpoints in 970.30 seconds of wall time. The richer island can hide early scarcity. A three-year release run and a long island endurance test remain unperformed on W4.1. The known basins already failed the required gate. No new validation seeds were used.

### Ten years in the groves

The two prescribed clears at ticks 81 and 181 were the only interventions. Neither grove had living oaks left at year ten under W4. Under W4.1 the two groves held **13 and 15 living oaks**, all established offspring, plus **107 and 131 viable oak seeds** respectively. There were 28 and 25 oak germinations. All 33 natural oak deaths were due to age, with four scripted clears accounted for separately. Each grove still held both shrub and oak. The groves retained 5,751 and 5,536 of the original 7,340 nutrients. In each run ten were harvested and the rest left the map in seeds. Stocks are finite even with local recycling.

### Twenty years in the basins

The [annual census](../superpowers/evidence/2026-12-13-w41/annual.csv) counts living trees separately from viable tree seeds. The [species ledger](../superpowers/evidence/2026-12-13-w41/fates.csv) groups events at the same tick before checking for absence and recovery. Shrub loss is the time in simulated years when both its stems and its seed bank were gone.

| Seed | Trees at 3 | Trees at 10 | Birch at 20 | Pine at 20 | Tree seeds at 20 | Shrub lost | High-ground nutrients at 20 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 20261207 | 13 | 19 | 1 | 14 | 49 | 7.87 | 1,023 |
| 20261208 | 9 | 17 | 7 | 8 | 51 | 10.20 | 975 |
| 20261211 | 12 | 27 | 17 | 0 | 57 | 5.93 | 1,028 |
| 20261219 | 17 | 25 | 6 | 8 | 56 | 5.84 | 1,092 |
| 20261220 | 17 | 22 | 7 | 9 | 53 | 7.27 | 1,005 |

W4 lost all living trees and viable tree seeds. W4.1 retained **77 trees and 266 tree seeds** at year 20. Every basin had both tree species in at least one form. In 20261211 pine had two seeds left after the last living pine died. That basin had just one living plant species. Every basin lost all carrot stock within one year and all shrub stock by year 11. No forced replacements were made.

**Deaths now track real depletion in the observed runs.** Among 523 basin tree deaths, the terminal factors were nutrients (188), age (187), flood (79) and shade (69). The [last daily observations](../superpowers/evidence/2026-12-13-w41/roots.csv) before all 188 nutrient deaths showed zero soil nutrients, free reserve and condition. Transfers at death equalled the recorded prepaid nutrients in every case. Under W4 all 205 nutrient deaths across the basins and groves had positive reserves at the prior daily observation. A terminal factor identifies the constraint at death and cannot explain the full stress history by itself.

**The resource budget still trends down.** Across five basins, nutrient stock at elevations 7 and above fell in all 100 annual intervals. It began at 14,130 and ended at 5,123. Successful seed movements brought in 81 and carried 4,381 to lower ground. Another 4,707 left the map directly from high ground. The arithmetic closes exactly. The entire maps still held 49,013 of 53,750 units. The [soil survey](../superpowers/evidence/2026-12-13-w41/beds.csv) used the final code to restore all 105 basin year boundaries. At every year end, all 1,092 lower supports per basin had at least 125 mm of water exposure, including films. All 366 higher supports were below that threshold. These are snapshots.

In the second decade, tree numbers fell from 110 to 77, viable tree seeds from 462 to 266 and total living mass from 148,831 to 99,596. Of the 188 nutrient deaths, 144 occurred in this decade. Complete accounting and a surviving forest at the endpoint do not establish equilibrium.

### Next decision

Keep W5 on hold. First examine the existing transport rules on both landscapes. Compare high-ground seed movements with the nutrient budget of flooded ground and check how often viable seeds reach exposed supports near the gap. Before changing any rule, determine whether the same decline persists in a larger landscape with different drainage. Local succession can legitimately fail. There is no evidence here for subsidizing nutrients, targeting a species, moving founders, granting seedlings a survival period or relaxing the W4 criteria. Preserve unseen seeds for independent validation after a candidate clears the development cases.

## Reproduction

Across all 146 arms, the [short-run index](../superpowers/evidence/2026-12-13-w41/checks.csv) and [long-run index](../superpowers/evidence/2026-12-13-w41/runs.csv) account for 4,067,896,267 simulated ticks and 12,796 checkpoints. The short and extended cases include repeated history. Only the original case lengths are scored.

Use the pinned mise toolchain at the root of this checkout. The [W4 study](2026-12-13-ecosystem.md#reproduce-the-long-runs) includes the two duration-only Go overlays and commands for the five 20-year basins and the two 10-year groves. Use those commands here and change the endpoint comparison’s CSV path to `docs/superpowers/evidence/2026-12-13-w41/runs.csv`. Leave the ordinary three-year cases unchanged. Allocate at least 45 GB of working space for all the cases together.

The following commands reproduce the shorter cases. Each failed ecological comparison exits nonzero. Keep all the daily tables and exit codes.

```sh
set -eu
X="$(mktemp -d)"
echo "$X"
go build -o "$X/worldlab" ./cmd/worldlab
trial() {
  "$X/worldlab" vegetation -case "$1" -seed "$2" -out "$X/$3"
  status=0
  "$X/worldlab" verify-vegetation -out "$X/$3" -csv "$X/$3.csv" || status=$?
  echo "$status" > "$X/$3.proofstatus"
}
for name in lineage competition geometry products scale grove; do
  trial "$name" 20261208 "check-$name"
done
for seed in 20261207 20261208 20261211 20261219 20261220; do
  trial forest-basins "$seed" "three-$seed"
done
```

The measured runs used `GOMAXPROCS=2`, separate directories for concurrent runs and `/usr/bin/time -lp`. The grove control used `-arm` for each of `bank`, `parents`, `neither`, `both` and `flood`, then combined those directories before verification. The short island pilot applied the same duration-only technique to `forest-island`, setting its duration to `15 * gardenDay`. For all extended or shortened runs the diagnostic overlay called [verifyArm](../../cmd/worldlab/vegetation_verify.go) on the recreated case using the original sample period, then wrote the independent daily rows without a header. Only the unmodified cases went through the release comparison logic.

### Cost on the island

The [18 benchmark samples](../superpowers/evidence/2026-12-13-w41/bench.csv) used W4 at `1aa7485` and W4.1 at `97e7f52`. Each run exercises the first soil and vegetation update at tick 3,000, then restores a disposable file store through 599 more ticks. All restored hashes matched. The checkpoint grew by 27,192 bytes, exactly 22 bytes per opening owner. The runs overlapped the long experiments. Time ranges overlap, so the medians give no reliable evidence of a speed change.

| Nine runs per version | W4 | W4.1 |
| --- | ---: | ---: |
| Last checkpoint, bytes | 11,405,820 | 11,433,012 |
| Median µs per tick | 103.7 | 99.1 |
| Median open and restore, ms | 524.7 | 520.8 |
| Allocations per tick | 172 | 172 |
| Highest observed backlog, ms | 19.27 | 57.45 |

Built with `GOMAXPROCS=2 go test -c -o "$binary" ./internal/runtime` in each checkout. Ran from each checkout’s `internal/runtime` directory with `GOMAXPROCS=2 "$binary" -test.run '^$' -test.bench '^BenchmarkW4CatchmentStaged600$' -test.benchmem -test.benchtime=3599x -test.count=1`. Interleaved the two binaries and extended the initial three pairs to nine because allocation byte counts varied.

### Reading the evidence

The [seven long runs](../superpowers/evidence/2026-12-13-w41/runs.csv) cover 3,110,400,362 ticks, 8,415 verified checkpoints and 302,694 daily rows. All seven had zero water, nutrient and mass residuals and zero capacity denials. The five basins took 1,741–1,753 seconds each and the groves 761–784 seconds each under concurrent load, excluding verification. Each long input matched its W4 counterpart except for the two law versions. The daily hashes cover the headerless CSV bodies.

The annual table follows the [W4 census definitions](2026-12-13-ecosystem.md#evidence-and-checks). Stock includes soil, free reserves, products, seeds and litter. Years count 60 days of 432,000 ticks. A species can return from zero stems while viable seeds remain. Compare `Alive` with `Seeds`. The flow columns cover the previous year. The `annual` column counts end-of-life events for annual plants. The survey counts water exposure at whole year boundaries. The two grove openings precede the scripted clears, and subsequent grove verifier rows come 181 ticks after the corresponding checkpoint census. Across the seven runs, 625 species-year observations of abundance, establishment, seeds, cumulative births, total biomass and richness agreed with independent daily records. Grove year zero was excluded from this comparison.

### Verification log


- Setup used `pnpm install --frozen-lockfile` and `go mod download`. The baseline `GOMAXPROCS=4 go test ./internal/world ./cmd/worldlab ./cmd/runtime` passed. The new regressions failed on W4 for the empty bed, buffered grants, saturation, turnover and the previous recovery boundary. The new reserve limit also exposed older fixtures that expected saturated roots to keep withdrawing or a stocked plant to cross a stress band. The revised tests exhaust free reserves before testing depletion and preserve collective overflow coverage. The corrected suite passed `GOMAXPROCS=4 go test -count=1 ./internal/world ./cmd/runtime ./internal/runtime ./cmd/worldlab`. These runs skipped PostgreSQL.
- The two follow-up tests failed as expected with `go test -count=1 -run '^TestW4PlantStateAllocator$/recruit' ./internal/world` and `go test -count=1 -run '^TestW41ClearAfterRootUptake$' ./internal/world`. After both fixes, `GOMAXPROCS=3 go test -count=1 -run '^Test(W41|W4Harvest|W4PlantStateAllocator|W4Schedule|W4Restart)' ./internal/world ./cmd/runtime ./internal/runtime` passed.
- `GOMAXPROCS=3 go test -race -count=1 -timeout=30m -run '^Test(W41|W4Restart|W4Schedule|W4CasesReplay|W4VerificationInputs|W4PlantStateUptake|W4Growth)' ./internal/world ./internal/runtime ./cmd/runtime ./cmd/worldlab` passed for the law. The final `GOMAXPROCS=2 go test -race -count=1 -timeout=30m -run '^Test(W41|W4PlantStateAllocator|W4Harvest)' ./internal/world` also passed.
- `GOFLAGS=-v make db-test` passed 126 top-level tests with no skips on disposable PostgreSQL 18. `make ci` passed with this database, including generated checks, formatting, vet, Go tests, type checks, 491 contract tests, 63 Mind tests, 561 web tests and rule-based smoke with file restart. No live model calls. The separate commands `pnpm --filter @symbios/web assets:check`, `pnpm --filter @symbios/web fixtures:check` and `pnpm --filter @symbios/web build` passed.
- Each extended arm and the island pilot ran `TestDiagnosticRecord` under a temporary Go overlay. Six census and five receipt analysis tests passed under Python 3. All 1,270 checkpoint states and 42 evidence file prefixes matched the separate three-year runs of the five basins and grove 20261208. The prefixes cover causes, owners, occupancy, samples, population, budgets and transfers. A temporary `TestBasinContinuation` resumed both original basins for years 3→4 and 10→11. All 244 daily comparisons, including starting checkpoints, matched the uninterrupted runs.
- A `TestBasinBeds` overlay restored 105 checkpoints through the final code, checked their recorded hashes and counted soil exposure. The computed annual and mortality tables matched the independent observations described above.
- `mise exec -- sh docs/wiki/run.sh build` passed with the existing chunk size warning. Local link and source checks covered 11 HTML pages, 62 source mirrors and 60 models. A headless Chrome check used the keyboard to compare 210 snapshots against the two census tables and checked 320, 390 and 1,350 px layouts.
