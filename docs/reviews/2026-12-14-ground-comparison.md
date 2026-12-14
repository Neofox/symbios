# A birch took root after one cut

**Digging one grass block increased time under water at that site by 19–29 simulated days. Only one of ten cuts met the clearing's succession criteria. None of the 30 arms passed the full forest check.** All 30 matched their independent repeats. Water, nutrient and biomass balances closed with zero capacity denials. The W4 gate stays open.

The comparison covered the five known basin seeds, six arms per seed and three simulated years per arm. Including repeats, that totals 4,665,600,000 ticks. No law or threshold changed.

In 23 of 30 arms, no tree sprouted in the clearing. Six others had a sprout but never reached the required canopy streak or tree majority. Nine arms fell short on established offspring across the map. All 30 met the biomass share requirement.

Changing 5,746 blocks beneath intact ground had **no measured ecological effect** across five climates. For each seed the original and layered worlds matched on every field reading, water and plant budget, population, owner, occupancy, cause and transfer table. The same was true for peat versus gravel beneath an undisturbed grass cap with a gardener present. All 38,010 daily census rows for the original worlds matched the [earlier study](2026-12-14-basins.md).

## After the dig

Subtract the undisturbed arm with the same gardener and buried soil. Water transfers and mean pooled area cover the whole map. Wet days refer to the target column, moisture to the adjacent receiving root zone, mass to living plants at day 180 and N to cumulative nutrient exports. All exported nutrients left in seeds. Excavation exported none.

| Seed | Bed | Infiltration Δ L | Drainage Δ L | Mean pool area Δ m² | Wet days Δ | Moisture Δ ‰ | Mass Δ | N Δ |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 20261207 | Peat | +330.091 | +27.445 | -0.00697 | +22.88 | -0.074 | +1,988 | +69 |
| 20261207 | Gravel | -37.813 | -4.810 | +0.01011 | +22.88 | -0.046 | 0 | 0 |
| 20261208 | Peat | -28.097 | +13.556 | -0.01214 | +29.15 | -0.009 | +526 | -5 |
| 20261208 | Gravel | -170.436 | +14.157 | +0.01319 | +29.19 | +0.001 | +1,362 | -41 |
| 20261211 | Peat | -173.063 | -75.822 | -0.01055 | +27.76 | -0.059 | +724 | -29 |
| 20261211 | Gravel | -36.242 | -3.428 | +0.01488 | +27.76 | +0.012 | +1 | 0 |
| 20261219 | Peat | -235.720 | +13.944 | +0.00008 | +20.32 | -0.299 | -138 | -36 |
| 20261219 | Gravel | -111.453 | +6.028 | +0.01407 | +19.34 | -0.025 | +720 | -1 |
| 20261220 | Peat | +19.110 | -7.034 | -0.00729 | +23.85 | +0.054 | 0 | 0 |
| 20261220 | Gravel | -35.932 | -8.326 | +0.01416 | +23.85 | +0.201 | 0 | 0 |

The largest change in average pooled area was less than 0.015 m², about 6% of a single column. The receiving zone's mean moisture shifted by less than 0.3 parts per thousand in every pair. Local ponding lasted longer after lowering the bed, with very little change in the average area of water across the map.

Subtracting the peat effect from the gravel effect gave **0.014–0.025 m² more mean pooled area** in these five climates. The corresponding difference in wet time at the cut was less than one simulated day either way. The difference in whole-map drainage ranged from −32.255 to +72.394 L. A higher drainage rate in the profile did not reliably predict the whole landscape's response. [All paired differences](../superpowers/evidence/2026-12-14-w5/effects.csv)

## The birch that reached high ground

On seed **20261219**, the birch at (3,4,10) died of flooding on day 24.86 in the peat control. After the dig it survived until day 32.75. The daily census at its roots on day 24 recorded 129 mm of water in the control and 124 mm after the dig. The [birch profile](../../worlds/fieldlab/manifest.json) sets the [flood exposure threshold](../../internal/world/roots.go) at 125 mm. The same two arms each had 138 days with at least half the clearing flooded. With the same cut into gravel the four low birches released no seeds and the clearing missed succession.

That short extension overlapped seed release. On day 31.02 the birch sent out four seeds. Two landed on the upper side of the clearing. One at (5,7,1) sprouted on day 33.21 and later dispersed seeds of its own. In the clearing, the five-day pioneer majority ended its first qualifying streak on day 7, the ten-day canopy streak on day 72 and the five-day tree majority on day 95.

**The clearing passed. The stand failed.** The whole-map check needs at least three established offspring in each of two species at both yearly censuses, with observed overlap between generations. Shrubs had 20 and 16, birches 2 and 4, and pines 1 and 2 on days 120 and 180 respectively. All three sustained the required biomass shares. The observations trace the seed and the conditions around it. They cannot isolate a single water pathway or explain how much later variation came from different populations drawing different random numbers.

The audit trail for this case is in `20261219/peat-dig`. In `causes.csv` follow `scn_000012`, its release at tick 13,401,000 to (5,7,1), target ordinal 0, and germination of that cohort as `scn_000075` at 14,346,000. The parent's death came at 14,148,000, versus 10,740,000 in the control. Use `occupancy.csv` for its support and `daily.csv` for the gap and established counts.

## Why the controls matter

Across the five seeds the creature-free layered opening and the peat control had the same bundle. The peat assignment happened to match the material already beneath the grass. The opening checkpoint states differed only by the addition of the gardener. On seed 20261207 a shrub germinated at (13,5,9) at tick 9,165,000 in the creature-free world. That germination was absent with the gardener standing on the same face. Creature occupation can also [block liquid expansion](../../internal/world/liquidclassify.go). The no-dig comparisons therefore keep the same actor throughout. These results apply to a single stationary gardener at this site.

## Trial design

[Water and biomass](../superpowers/evidence/2026-12-14-w5/hydrology.csv) · [Forest checks](../superpowers/evidence/2026-12-14-w5/forest.csv) · [Inputs and repeat digests](../superpowers/evidence/2026-12-14-w5/identities.csv)

**Without a creature.** Start with `forest-basins/single`, 48 × 32 × 32 blocks, two springs, two ponds, 19 scenery founders and two named carrots. Apply [GenerateGeology](../../internal/world/geology.go) once to the second arm. Only grass qualifies for the [frozen](2026-12-14-geology.md#frozen-inputs) damp margins rule here. Seed 20261214 gives 0–4 peat blocks, 4–8 grey clay blocks and then limestone where space permits. Of the changed cells' lateral faces, 28 face air or water inside the map. No supporting top changes. The frozen depth-zero deposit needs bare sand, absent here. The trial cannot estimate the effect of an outcrop replacing a rooting surface.

**With the gardener.** On this terrain assign peat or gravel to (15,4,9). Only that buried cell differs. For each soil keep a control and submit one dig at tick 1 in the other arm. It starts at tick 2, removes the grass cap at (15,5,9) at tick 21 and yields one dirt block. Grass at (15,4,10) and (15,4,11) leads to the western pond beginning at z = 12. Measure the first of these receiving sites, level with the completed cut. No external drain. No assumption that all runoff passes through this site.

The [island profiles](../../worlds/island/manifest.json) use lab names `w5_peat` and `w5_gravel` to preserve both [fieldlab pond soils](../../worlds/fieldlab/manifest.json). Peat has 180 mm capacity, 18 mm/h infiltration and 2 mm/h drainage. Gravel has 20, 90 and 48 respectively. Each cut exposes 0.25 m² with 45 L or 5 L capacity. The edit grants no second opening allocation. Species inherit eligibility from field dirt, clay and gravel for peat, grey clay and gravel respectively.

**Common inputs.** Use the original gap (x = 2–9, z = 0–7) and reference (x = 2–9, z = 8–15), keeping every elevation. The cut is outside both. The [design hash](../../cmd/worldlab/ground_comparison.go) pins manifests with climate seed zeroed, entities, opening fingerprints, commands, ordered schedule and masks. Check the actual climate seed separately. No rain overrides. Match opening plants and their random stream, then all four regional weather projections at tick 0 and every 3,000 ticks. Later populations may consume different draws.

## How to read the tables

- Infiltration, drainage and runoff are map totals in mL. For the cut and receiver, divide each shared root zone's water in µL by capacity in mL, rounding down to permille. Divide each sum by 25,920 for the time mean.
- Count columns occupied by liquid after each five-minute field interval, excluding tick 0. Multiply column-periods by 0.25 m² and divide by 25,920 for mean area. Divide site periods by 144 for sampled days. Short events between observations can be missed. Opening water counts only the two spring and 48 original pond columns while occupied. Other columns exclude that footprint, site and receiver.
- [W4](../../cmd/worldlab/vegetation_verify_gates.go) counts a flooded day at 32 or more gap faces with at least 125 mm exposure including films. Succession needs pioneer and tree recruitment by days 30 and 90, ten consecutive days of tree canopy on at least 16 faces with new tree cover by day 150, and five-day pioneer then tree biomass majorities. A zero tick or streak end means absent. Living trees include sprouts. Sustained shares require at least 5% of living biomass on 30 days in year three for each of two species.
- Check finite liquid, combined water including µL and soil ledgers every tick. Check population stocks at field intervals and actions. The [independent verifier](../../cmd/worldlab/vegetation_verify.go) checks receipts and balances and compares records with restored checkpoints. N losses include soil excavation, plant excavation, harvest and seed export.
- SHA-256 digests cover the opening plant record and RNG, weather (concatenated ASCII digests of ordered four-region arrays), supplementary fields, ordered events and final state. The normalized report sets only throughput to zero and includes standard table and checkpoint digests. One digest represents both runs after an exact match. Repeats check determinism and add no independent climates.

## Reproduce

Use Go 1.27.4 on darwin/arm64 and fresh output paths. Allow about 5 GB per seed before compression. The recorded runs used one process per climate concurrently and gzipped `population.csv` and `samples.jsonl` after each verified pair.

```sh
set -eu
unset OPENAI_API_KEY
root=$(rtk proxy mktemp -d)
rtk proxy go test ./cmd/worldlab -run TestW5GroundComparison
rtk proxy go build -o "$root/worldlab" ./cmd/worldlab
for seed in 20261207 20261208 20261211 20261219 20261220
do
  GOMAXPROCS=1 rtk proxy "$root/worldlab" geology -case ecology -seed "$seed" \
    -out "$root/$seed" > "$root/$seed.log" 2>&1
done
```

For the one-day pilot add `-ticks 432000` and use another directory. It reports `forest=partial`. Each full run must exit zero and print six `repeat=exact` lines. Exit status verifies evidence integrity. Each line reports the separate ecological verdict. The command retains a full arm and its independent `repeat.json`. Read `daily.csv` in [daily verifier column order](../../cmd/worldlab/vegetation_verify_summary.go) without a header. `fields.csv` includes opening and interval readings. This command checks its own geology arms. Historical W4 evidence, criteria and verifier remain unchanged.
