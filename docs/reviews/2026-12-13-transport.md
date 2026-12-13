# Nutrient transport and landscape drainage

13 December 2026

**Keep W5 on hold.** Correcting water spread and settlement resolved both technical failures on the wider terrain. The original basins still missed local succession in four of five histories. The [W4.1 acceptance decision](../superpowers/specs/2026-12-13-world-4-1-nutrients.md) keeps those requirements binding. Changing the experimental terrain cannot substitute for a pass.

We found no unexplained loss of nutrients. The largest risks are the number of places where a seed can actually grow, the limited reach of surviving trees and the loss of stock over finite edges. Every eligible clearing belongs to the same flood-prone terrace. The existing test measures succession after a short window of seed delivery. It gives little evidence about regrowth beside a persistent stand. No plant was placed, rescued or given nutrients during the comparisons.

## Where the nutrients went

The [original W4.1 census](2026-12-13-nutrients.md#twenty-years-in-the-basins) found a loss of 9,007 nutrient units from high ground across five 20-year basins. The units moved with seeds. Of the successful movements, 4,381 went downhill and 81 came uphill. Another 4,707 left the domain directly from high ground. Root uptake, maintenance, prepaid products and litter move nutrients between stores at the same site. There is no dissolved nutrient flux in the W3 water model.

**Geometry predicts the split.** All 13,389 woody flights from supports at y ≥ 7 cleared the highest terrain. Birch and pine draw from 316 nonzero lattice offsets within ten blocks. Shrub draws from 112 within six blocks. Their wind biases are zero. For each observed parent location and radius, count destinations in the disk, divide by its size and multiply by that parent's launch count. Sum over locations. The [measured and expected totals](../superpowers/evidence/2026-12-13-transport/flights.csv) agree closely. This comparison conditions on where the trees grew and how often they produced seeds. It cannot predict a new forest.

| Destination of a unit launched on high ground | Observed | Expected |
| --- | ---: | ---: |
| Beyond the volume | 4,707 | 4,642.5 |
| Lower soil | 4,381 | 4,431.2 |
| Last southern row | 351 | 335.6 |
| Other high soil | 3,442 | 3,476.8 |
| Unusable landing, returned as litter at source | 508 | 503.0 |

**Some upland stock is inaccessible.** The southern edge at z = 31 has 46 soil faces per basin. The stem footprint extends toward increasing x and z from its pivot. A 2 × 2 sprout cannot fit here. The next row down is a different elevation and uses separate root zones. The [five histories](../superpowers/evidence/2026-12-13-transport/long.csv) recorded zero germinations on this edge. Its stock rose from 1,610 to 1,961, including 1,945 in soil, 14 in seeds and two in litter. This row alone held 38.3% of the remaining 5,123 high-ground units. Elsewhere on high ground the stock fell from 12,520 to 3,162. This last number is an upper bound on what plants could reach.

**Arrival does not guarantee establishment.** By day 90 only ten birch or pine seeds had landed in the five fixed clearings combined. Four reached high ground. One had germinated and three were still viable with enough suitable time. Space was scarce. In 20261220 the birch at (9,7,3) arrived at tick 11,625,000. A shrub died at tick 48,009,000. Its withered footprint persisted for 2,592,000 ticks. The birch germinated at 50,604,000, the next vegetation step after clearance. No exception was added to growth or competition.

## Why the spring basins stay wet

The [terrain](../../cmd/worldlab/layouts.go) has two closed valleys. Their fixed spring heads are recessed behind a lip. Water rising in the valley can spill back into the spring. There is no lower sea connection. The net flow into the two springs was 87.10–87.24% of admitted rainfall over the five histories. This is a signed balance over twenty years. It includes both absorption and emission.

A lip at layer 7 over a −2,000 mm origin has a 1,500 mm bottom. Add the existing 375 mm spill head and the equilibrium reference is 1,875 mm. The y = 6 soil surface is 375 mm underwater at that level. The y = 7 surface is 125 mm above it. Each valley has 24, 276, 414 and 546 water cells in layers 4 through 7 when filled to that reference. At 125 L per full cell and 0.25 L per millimetre per column, this gives 140,438 L per side. Draining to 125 mm of cover on y = 6 requires losing 34,125 L per side. A flowing outlet can coexist with persistent submergence.

At all 100 historical year ends, every lower soil face was exposed to at least 125 mm of water and no high face reached that threshold. Every daily observation of the gap from day 46 through day 1,200 had 32 of 64 faces flooded across all five seeds (5,775 observations). These are samples. The three-year succession test also depends on the specific location of survivors and where the next seeds fall.

## What changed in the engine

The two original wider trials with liquid law 4 both failed the technical capacity gate. We retained those failures during diagnosis. There were only four water bodies of the allowed 256, no body denials and no liquid writes on either flagged tick. Both had used all 8,192 routing visits. An extra litre of pending water drew attention to an already passable column that should have been blocked.

| Seed | Tick | Walkable support | Body litres | Upper cells filled | Upper cells affordable |
| --- | ---: | --- | ---: | ---: | ---: |
| 20261208 | 16,158,000 | (74,4,31) | 72,312 | 345 | 347 |
| 20261220 | 15,816,000 | (49,4,31) | 71,533 | 320 | 322 |

Both bodies had 492 full lower cells. Subtract 61,500 L. The remaining litres support up to ⌊8 × litres / 249⌋ upper cells at the 125 mm minimum with half-up rounding. The pending litre did not change either count.

- **Liquid law 5.** A volume gain can fund another cell before the existing surface rises a rounded millimetre. [The writer](../../internal/world/liquidmerge.go) rechecks shallow edges on gain or redistribution. A merger can fund an edge even as the level falls. A receding pool can also yield a shared edge to another claimant. The initial frontier records shallow and creature-occupied cells so a later gain or move can release them. Cells already affordable at startup enter the first ordinary budgeted pass.
- **Settlement.** After the first fix, 20261220 still showed a real one-litre delay. A bed held 1,234 mL and received 934 mL of change. The existing offer covered only its original whole litre. A queued bed in direct contact with the same body can now return the extra litre from change at once. Unresolved paths and active routing walks retain their water. The [field writer](../../internal/world/liquidfields.go) continues to account for every transfer.
- **Lab observation.** A candidate cell must first lie below the projected rounded surface. Then the writer tests its minimum depth with that cell added. The [projection](../../internal/world/labmeasure.go) now uses both conditions. Over 288 full columns an extra 32 or 35 L leaves the rounded surface at the next layer's bottom. At 36 L it rises one millimetre and one new cell fills. [Tests](../../internal/world/liquidfields_test.go) compare the prediction to actual writes. Neither original delay was this false positive.
- **Seed receipts.** The [independent verifier](../../cmd/worldlab/vegetation_verify_seeds.go) now rejects an off-map loss without a reachable exit and a placement loss without a possible failed landing. It checks clipped rays, corners, overhead obstructions and the first solid face. Seven impossible cases passed before the correction. For recruits, each of the sprout, young, mature and fruiting stages needs at least its duration rounded up to a whole vegetation interval. A later check uses the exact germination tick for this lower bound on all three release causes. Stage samples can be a day old. Founders may start partway through fruiting. A loss receipt omits the sampled offset, so the check establishes feasibility only.

**Recovery boundary.** Start a fresh store on liquid law 5. Keep old W4.1 format 12 stores with their original liquid law 4 runtime and bundle. Protocol 6.0.0, block format 2 and private format 12 stay unchanged. These changes affect future simulation and saved waiting work. Release criteria, precipitation, plant rules, species profiles, seed radii, terrain bundles and the fixed comparison sites are unchanged.

## The paired landscapes

We held the [two development seeds](../superpowers/plans/2026-12-13-nutrient-transport.md), 21 founders, weather inputs, species, starting vegetation RNG, observation schedule and both 8 × 8 comparison sites fixed. The gap stays at original block coordinates x = 2–9, z = 0–7. The reference is immediately to its south. Once vegetation diverges, later draws may go to different parents. The same seed cannot hold their subsequent histories fixed.

- **Original** (`same`) uses the 48 × 32 basins. Its first diagnostic overlay on liquid law 4 reproduced the archived reports for 20261208 and 20261220 apart from throughput. All 362 checkpoint references, recorded event digests, file digests and daily CSV bytes matched.
- **Outlet** opens four stone columns on the central ridge (x = 23–24, z = 15–16) to a 2 × 2 fixed sea receiver at layer 4. Both sides can discharge to that boundary. The soil and opening populations remain intact. The sea supplied zero water.
- **Wide** adds 16 blocks to each edge by extending the nearest column, with no extra founders. The 80 × 64 domain shifts the horizontal origin by −8 m on each axis to keep the original ground, four weather regions and soil lattice aligned. The margin changes catchment area, adds 24,640 nutrient units and provides new rooting space. It cannot isolate a pure change in seed export probability.
- **Both** combines the outlet and wider extent.

All eight three-year histories finished with the original limits on liquid and seed work. The [soil survey](../superpowers/evidence/2026-12-13-transport/beds.csv) counts only the original 1,458 soil faces. At year three there were 1,092 flooded faces without an outlet and 552 with one. Exposure on the original y = 4 floor stayed near 375 mm in the drained cases. The newly exposed bands at y = 5 and 6 include the lower half of the gap. There were 32 flooded gap faces without an outlet and zero with it.

Every row below starts with **2,826 units of high-ground stock**. The columns describe the original 48 × 32 area. Arrows count nutrient units over three years. Net exchange with the margin is positive when the original high ground gains stock. The last column counts living trees on the original site at day 180, including sprouts.

| Landscape | Seed | High → low | Low → high | High → outside map | Net margin → high | High at year 3 | Trees high / low |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | 20261208 | 254 | 20 | 250 | 0 | 2,342 | 13 / 0 |
| Original | 20261220 | 261 | 18 | 260 | 0 | 2,323 | 17 / 0 |
| Outlet | 20261208 | 233 | 244 | 235 | 0 | 2,602 | 16 / 11 |
| Outlet | 20261220 | 307 | 193 | 296 | 0 | 2,416 | 18 / 23 |
| Wide | 20261208 | 324 | 26 | 0 | −37 | 2,491 | 12 / 0 |
| Wide | 20261220 | 320 | 20 | 0 | −61 | 2,465 | 14 / 0 |
| Both | 20261208 | 304 | 272 | 0 | +31 | 2,825 | 19 / 20 |
| Both | 20261220 | 319 | 242 | 0 | +62 | 2,811 | 19 / 24 |

**Drainage made uphill transport possible at a much larger scale.** With the outlet, lower plants released 437 units back to the high ground across the original-size pair, up from 38. Widening alone kept all original launches within the map, but left few sources below the flood line. The southern strip recorded 46 germinations in the wider pair and 40 in the wider pair with an outlet. The footprint rule stayed identical.

**Losses continued at the new boundary.** Through year three the two wider drained maps exported 469 and 350 units respectively, all from plants in the margin. The original high ground received 816 units from this new land and sent 723 back. Closing the accounts for just the original rectangle would miss that support.

## Ten years without intervention

We repeated the two original controls and the two combined changes from tick zero to day 600. The first three years overlap the short runs. The [annual accounts](../superpowers/evidence/2026-12-13-transport/annual.csv) use end-of-year stocks and flows during the preceding year. `out` is cumulative. A high or low measurement always refers to the original terrain. `margin` covers the entire extension. A zero in `treeGapHigh90` after year two is expected because this count stops at day 90. Each three-year comparison uses only the original 180 days.

| Landscape | Seed | High stock, year 10 | Lower stock | Margin stock | Cumulative exports | Trees on original land | Trees in margin |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original | 20261208 | 1,645 | 8,493 | — | 612 | 18 | — |
| Original | 20261220 | 1,583 | 8,516 | — | 651 | 22 | — |
| Both | 20261208 | 2,695 | 8,225 | 20,923 | 3,547 | 64 | 213 |
| Both | 20261220 | 2,876 | 8,252 | 20,835 | 3,427 | 56 | 209 |

In the original pair high stock declined in all twenty annual intervals. With both changes, one site lost 131 units over ten years and the other gained 50. The first site declined in each of the final six years. The second held its year-nine value. Over the decade the two original uplands together received a net 370 units from the added land and transferred a net 451 to lower ground. The balance closes to the unit.

In the combined cases, pine accounted for 56 of 64 and 50 of 56 trees in the original rectangle. Its two populations also held 449 and 423 viable pine seeds against 41 and 60 birch seeds. **All 94 remaining shrubs and all 113 shrub seeds were in the margin.** Both larger maps lost roughly a tenth of their starting stock as seeds. A larger, better-drained landscape supported a much denser forest. Ten years here do not establish an equilibrium or give a reason to restore a particular species by hand.

## Release comparison

The [standard three-year comparisons](../superpowers/evidence/2026-12-13-transport/runs.csv) remain binding. Only 20261219 met every requirement on the original terrain. All five met the biomass share check. Four met the separate establishment requirement. None showed an accounting or capacity failure. The comparison sites and windows are the same as in [W4.1](2026-12-13-nutrients.md#three-years-in-the-basins).

| Original seed | First tree in gap, elapsed day | Canopy streak by day | Tree majority by day | Result |
| --- | ---: | ---: | ---: | --- |
| 20261207 | 31.1 | — | — | Neither canopy nor majority |
| 20261208 | — | — | — | No tree arrival, one established species |
| 20261211 | 136.1 | 163 | 167 | Recruitment and canopy too late |
| 20261219 | 27.3 | 67 | 67 | Passed |
| 20261220 | 30.0 | 141 | — | No tree majority |

**One run missed two requirements.** In [the stand census](../superpowers/evidence/2026-12-13-transport/establishment.csv) each of the five histories had birch, pine and shrub at or above the 5% biomass threshold on all 60 days of year three. In 20261208 only shrub also had at least three established descendants on both day 120 and day 180. Birch had two and five, pine had one and three. A birch at (29,7,3) was still a sprout on day 120 and young at the day 121 reading. The earlier liquid law 4 run had three established birches at both censuses. We checked the full verifier output because the first line reports only the local failure.

The outlet alone passed for 20261220. In 20261208 it produced a tree majority by day 166 but the first tree in the gap took nearly 109 days. Neither wider undrained trial passed. With both changes, 20261208 recruited a tree exactly on day 90 and reached tree majority on day 176. It passed. Run 20261220 first recruited a tree at tick 73,524,000, over 170 days in. A well-supplied stand can still miss one clearing.

### How representative is the clearing?

The [opening selector](../../cmd/worldlab/vegetation_cases.go) admits just [five adjacent pairs](../superpowers/evidence/2026-12-13-transport/sites.csv). Their 8 × 8 clearings begin at x = 2 through 6, all at z = 0, with a reference stand eight blocks to the south. At the start, each of the 64 positions has room for either kind of sprout if tested in isolation. The two highest scores tie. The first in scan order wins, with six trees and one shrub able to reach the clearing.

On days 46, 90 and 180 in every original history, the 32 upper faces of each clearing had less than 125 mm of water. The other 32 and the opening source sites in each adjacent stand had at least 125 mm. Of the 32 drier faces, 23–27 were within reach of at least one opening tree in that stand, and zero were within reach of its shrubs. These are geometric possibilities. A parent must survive to fruit, the draw must reach the site and space must still be free. The five windows overlap and cannot serve as independent replications.

The [35 original parents](../superpowers/evidence/2026-12-13-transport/parents.csv) in the selected reference stands all died from flooding. The 15 birches died between days 15.4 and 33.3, the 15 pines between 30.5 and 34.6, the five shrubs between 40.1 and 43.1. Across the five runs their trees launched 108 seeds. Nine entered the clearing and only two reached its upper half, both birch. All 19 shrub seeds from these parents that reached the clearing landed in its lower half. Other parents and later generations can still contribute.

**Implication for W5.** Keep the original scores and the fresh validation seeds. Before considering a change to the release criterion, distinguish recovery from a transient, flooded stand from regrowth beside a persistent seed source. A useful next measurement is the distribution of source survival and high-ground delivery at eligible island clearings. No alternate site or rule was used to advance this gate.

### Island pilot

The island is a separate test. A 15-day pilot on the installed island with 20261208 completed 6,480,000 ticks and 16 verified checkpoints. Compared to the [previous pilot](2026-12-13-nutrients.md#controls-and-island), the first daily difference was on day six. Both ended with 2,086 living plants, nine species and 497 viable seeds. The new endpoint had 414,060 living mass units versus 413,663 and 1,086,653 L of finite water versus 1,087,280 L. This pilot cannot establish long-term stability. No full island release or endurance run was made. No unseen validation seed was used.

## Verification and cost

The simulation runs use the liquid writer at `53fbf9c`. The [lab projection correction](../../internal/world/labmeasure.go) followed in `3e9f327`. Review added two further cases at `11ba28a`, a merger that lowers the surface but funds an extra cell and an initially occupied edge that becomes vacant. At `14d45db` we also queued spreads already possible at startup. All three changes are in the unreleased liquid law 5. The three-year and ten-year rows use overlapping days. Treat the extended arms as diagnostics only.

- **Technical checks.** The 149 complete runs covered 2,460,855,905 ticks and 7,871 checkpoints. The 130 controls and three scale arms passed. Against W4.1, 132 of 133 control and scale arms had identical event digests and daily counts. The flooded grove differed on days 43–46. Both histories ended with zero living oaks. This comparison is separate from the five basin release decisions.
- **Replay.** At `11ba28a` a second run via `runtime.RunLabWithInputs` compared the cursor, full state hash and cumulative event digest with stored evidence. All 4,395 basin checkpoint references and all 15 terminal event digests matched, as did the 16 island references and island digest. Four three-year repeats use the first 181 daily observations of the ten-year replay, including day zero. Those 724 references and their daily CSV rows also matched the longer originals. We checked 2,288 paired weather observations. All 61 regional stock transitions balance.
- **Startup comparison.** Against the original 149 runs the final code reproduced 148 opening hashes. In the flooded grove it recorded an occupied cell (5545) waiting for a creature to move. This single waiting entry explains every one of the 37 different checkpoint states through tick 6,912,181 on rerun. The final hash, event digest and all evidence files except the checkpoint index matched. The original and final startup paths produced identical basin and island opening states.
- **Review fixes.** `GOMAXPROCS=2 go test -count=1 -run '^TestW4VerificationReleaseAge$|^TestLiquidOpeningSpread$' ./internal/world ./cmd/worldlab` reproduced six premature releases and a funded opening cell left dry at 20,297 L. Both tests now pass, including a checkpoint before the first water step. The broader suite exposed artificial pools that could spread at startup. The test setups now explicitly isolate the fixed receiver, the overfilled target under an air gap and the idle pool. The original conservation, fairness and restart checks remain. An independent second review accepted both corrections.
- **Receipt audit.** The final age bound accepted all 125,969 release, placement and export rows across the 149 arms, including 121,332 rows from recruits. Counts include overlapping prefixes. Fresh verification of the five original basins and all six control and scale cases, including the repeated flooded grove, produced identical daily CSV files and the same verdicts.
- `GOMAXPROCS=2 go test -count=1 -run '^TestW4VerificationSeedLoss$' ./cmd/worldlab` first failed on seven invalid receipts. After correction all 13 examples passed. The stricter checker reproduced the six case tables for the archived 130 controls and three scale arms byte for byte. Three alternating verification runs on archived lineage took 35.14–57.04 seconds before and 33.45–79.08 seconds after. Load varied, so this is inconclusive for timing.
- `GOMAXPROCS=2 go test -race -count=1 -timeout 30m -run '^Test(NoFallBodyLosesNothing|FallTargetIsLowerAtCommit|CompetingBodiesShareFlowBudget|NotLowerTargetMergesWithOneWrite)$|^TestLiquid(OpeningSpread|OpeningApproachVacated|DepthWaitAfterMerger|ProjectionAtLayerBoundary|DepthWaitChangesClaimant|SpreadWithinRoundedLevel|ChangeDuringRouting)$|^TestKernel(Schedule|RefusesAChangedSchedule)$|^TestW3(Pool|SharedClaimant|Occupied|FullTable)|^TestW4Verification' ./internal/world ./cmd/worldlab` passed. Ordinary tests cover the remaining packages. The race detector was scoped to the changed systems.
- `GOFLAGS=-v make db-test` passed all 126 top-level tests without skips against an isolated PostgreSQL 18 cluster. `make ci` passed generated checks, formatting, vet, Go, typechecking, 491 contract tests, 63 mind tests, 561 web tests and the offline smoke suite including restart. An earlier run timed out in the sun-shadow camera test under load. Pausing the simulations during the TypeScript checks resolved it with the original five-second timeout. No live model calls.
- For the water benchmark, compile with `go test -c -o "$W/water.test" ./internal/world`, then run from `internal/world` with `GOMAXPROCS=2 "$W/water.test" -test.run '^$' -test.bench '^BenchmarkIslandBreachWaterStep$' -test.benchmem -test.benchtime=100x -test.count=1`. Three alternating runs with the simulations paused gave 1.832, 1.843, 1.943 ms per step on `ddc7690` and 1.844, 2.001, 1.841 ms on `11ba28a`. After all review fixes, three further alternating runs gave 1.836, 1.797, 1.796 ms on `ddc7690` and 1.796, 1.808, 1.877 ms on `9540ce4`. Both used 2,156 allocations per step throughout. The small difference between medians is within the spread. This benchmark covers a 256-write breach. A large population of shallow edges can still be expensive because a changing body scans its material's waiting list.

## Reproduction

Run the tests and experiments from the repository root with the pinned mise toolchain. To reproduce the historical runs, use the [previous instructions](2026-12-13-nutrients.md#reproduction) at `ddc7690`. The [diagnostic overlays](../superpowers/evidence/2026-12-13-transport/layouts.py) here change only the local case builder in a separate World Lab executable. Each case uses a fresh directory. For the ten-year comparisons they also extend the case to 600 days. Ignore the ecological score outside the standard three years. Inspect the verifier message and keep all exit codes, including nonzero ones.

```sh
set -eu
W=$(mktemp -d)
echo "$W"
python3 docs/superpowers/evidence/2026-12-13-transport/layouts.py "$W/overlays"
go build -o "$W/lab" ./cmd/worldlab
trial() {
  exe=$1
  name=$2
  seed=$3
  out=$W/$4
  "$W/$exe" vegetation -case "$name" -seed "$seed" -out "$out"
  status=0
  "$W/$exe" verify-vegetation -out "$out" -csv "$out.csv" || status=$?
  echo "$status" >"$out.proof"
}
for caseName in lineage competition geometry products scale grove
do
  trial lab "$caseName" 20261208 "check-$caseName"
done
for seed in 20261207 20261211 20261219
do
  trial lab forest-basins "$seed" "lab-$seed"
done
for layout in same outlet wide both same10 both10
do
  go build -overlay="$W/overlays/$layout.json" -o "$W/$layout" ./cmd/worldlab
  for seed in 20261208 20261220
  do
    trial "$layout" forest-basins "$seed" "$layout-$seed"
  done
done
```

To reproduce the clearing comparison, enumerate every eligible gap and reference pair in `forestRegions` before pruning by score. Use the same 64-face tests on both windows. Count each destination once per group if `LabSeedReach` succeeds for any opening parent in the reference stand. At days 46, 90 and 180, intersect those opening possibilities with the faces below 125 mm of water. The three readings agree in every column of `sites.csv`. Join the tick-zero reference owners to their final `flood` rows and group their `release`, `placement` and `off_map` debits by original owner. For `establishment.csv`, use the global daily rows for days 120 and 180, including the overlap flag and the year-three share counter. A sprout has yet to qualify.

To reproduce the soil survey, restore each sampled checkpoint against its matching bundle and call `FieldAt` for every original column at y = 3 through 8. Keep only soil supports. Count `ExposureDepthMM() >= 125`, including pending film. Use `occupancy.csv` for the gap. The area of a soil face is 0.25 m².

For each year boundary, count zone nutrients, reserves and prepaid yields on all owners, seed stock and litter. In these plots every yield item and seed costs one nutrient. Subtract the margin from positions on each extended axis before assigning the original rectangle. The extension follows the patch lattice. No root zone crosses this boundary. In `causes.csv` use `release` for source-to-destination transfers and `off_map` for exports. The `merge` record is a second receipt for the same arrival. Failed placements stay local. For each region and each year check that the change in stock equals arrivals less departures. Check that adding exports back to the three stocks gives the opening total.
