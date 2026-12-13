<script setup>
import BasinHistory from './components/BasinHistory.vue'
import IrrigationComparison from './components/IrrigationComparison.vue'
</script>

# World Lab

Can one dig irrigate a garden? Both runs start with the same seed, terrain and plants. In one, the gardener removes a block at **(15, 4, 7)**.

## One dig, two outcomes

Compare the bed at **(19, 3, 7)** after two simulated hours. Select a capture to enlarge it.

<IrrigationComparison />

The channel raised the carrot’s condition by **22.7 percentage points**. Root uptake shows how much of the plant’s water request the soil supplied at the last soil update. The condition score tracks the plant’s response to its surroundings. These historical captures show the W3 experiment. On protocol 6.0.0 the two site histories still match W3.1 byte for byte. The dry plant received 0 of 17 mL at tick 72,000. The irrigated one received all 17 mL.

## Try it in 3D

From the repository root, run these commands in separate terminals after installing the workspace dependencies.

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

1. Open the [local lab viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced). Each tab starts its own paused Go simulation.
2. Enter **72000**, select **Go**, then pick the carrot at **(19, 3, 7)**. Use **Step** to advance one tick or **Play** to watch the flow.
3. Stop the Go process and restart it with `-arm control`. Choose **Tools → Reconnect**. A different experiment starts at tick zero. Repeat the same jump and selection.

The lab runs on loopback, separate from the live island. Reconnecting to the same experiment replays to the selected tick and probe. Up to four sessions can run together.

## Follow a carrot lineage

A 60-day trial follows one carrot seed, the plant that sprouts from it and a seed that plant releases. The dry run and the empty bed are controls. The untracked run checks whether observing the family changes the simulation.

Keep the local viewer running. Stop the irrigation server and run the following commands from the same checkout. Allow about 1 GB of free space for a fresh export.

```sh
mkdir -p .data
out="$(mktemp -d .data/w4.XXXXXXXX)"
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" vegetation -case lineage -seed 20261208 -out "$out/lineage"
"$out/worldlab" verify-vegetation -out "$out/lineage"
"$out/worldlab" view -case lineage -arm seeded -seed 20261208 -results "$out/lineage/seeded"
```

Choose **Tools → Reconnect**. Pick a bed, open **Population history** and seek to a recorded sample. The charts show live biomass, stem count, number of living species and the selected species’ share of live mass. Switching regions changes the sample area. A vacant bed can still have seeds or litter.

| Tick | Supporting block | What changed with seed 20261208 |
| ---: | --- | --- |
| 495,000 | (18, 4, 10) | The opening seed sprouted. |
| 5,640,000 | (18, 4, 10) | The first plant bore a crop. |
| 6,504,000 | (18, 4, 10) | The parent withered and released seeds. |
| 6,954,000 | (20, 4, 8) | Its tracked child sprouted on a different bed. |
| 12,090,000 | (20, 4, 8) | That child fruited. |
| 12,954,000 | (20, 4, 8) | The child released its own seeds. |
| 22,674,000 | (21, 4, 7) | The next tracked seed expired without sprouting. |

Nine seeds germinated across the plot. At day 60, no live carrot or viable seed remained. Decomposition returned 574 nutrient units to soil in W4.1. The W4 plot returned 1,501. These are cumulative transfers, so the same unit can cycle many times. Read `lineage.jsonl` for the tracked family and `causes.csv` for the wider plot. Family success did not guarantee continued occupation.

For the grove trial, replace `lineage` with `grove` in the case name and paths. Export and verify all arms together. Only in the `view` command, use `-arm both` and `-results "$out/grove/both"`. The grove takes longer and needs several gigabytes. At tick 181 the last clearance leaves a vacant bed at (11, 4, 11). Watch for a new owner and compare incident light with the light that reaches it beneath the canopy. The [roadmap](/roadmap) links to the five grove comparisons and the independent basin and island runs.

## Can trees return too quickly?

The forest trials also check which species get there first. The test opening must spend five consecutive days with more than half its live mass in pioneering shrubs or berries, followed by five days with a tree majority. The first held-out island in Freeze 1 failed this check even though new trees eventually covered all 64 faces. A maple sprouted before the first shrub. On day 32, when pioneers had their largest share, they held 53 of 485 units of live mass. Trees led every day the gap was occupied.

A separate technical limit stopped one shrub seed from entering an already crowded bed elsewhere on that island. The first run remains a failed experiment. In Freeze 2, pioneer seeds stay viable for 18.75 days and mature trees need 144 productive hours before a crop. The same historical seed now passes the check. [New forest trials](/roadmap) use fresh seeds.

## When seeds cannot take root

The first Freeze 2 basin run and its repeat used the same weather seed, 20261208. Flooding killed the nearby birches before they released a crop. The pines scattered 16 seeds, all outside the gap or off the map. One later birch seed from another stand reached the gap at tick 32,469,000.

Its bed at (8, 7, 2) was vacant, with suitable soil and at most 4 mm of water. It accumulated enough suitable time to sprout. But a sprout needs a 2 × 2 footprint. Neighboring shrubs occupied part of that space on every attempt, including one tick when a new shrub took the adjoining spot first. The seed was still in the soil at the end of year three.

With seed 20261220, two birches sprouted in the same gap. New tree crowns covered **26 of 64 faces at their peak**. The gap recovered, yet across the landscape only shrub had at least three established offspring at both year ends.

## How the forest trials are scored

In the gap, a pioneer must sprout by day 30 and a tree by day 90. Pioneers must hold more than half the live mass for five consecutive days, then trees must do the same. By day 150, trees must have covered at least 16 faces for ten consecutive days, with at least one face under a new tree each day.

The table gives the day each streak first ended. The final column counts species with overlapping generations and at least three established offspring on both day 120 and day 180 across the entire landscape.

| Landscape and seed | Pioneer majority | Tree cover | Tree majority | Established species |
| --- | ---: | ---: | ---: | ---: |
| Island 20261208 and repeat | 11 | 74 | 85 | 7 |
| Island 20261220 | 11 | 43 | 46 | 7 |
| Basins 20261208 and repeat | 13 | — | — | 1 |
| Basins 20261220 | 14 | 68 | 80 | 1 |

At least two species must meet that establishment test. A separate test requires at least two species to hold at least 5% of live biomass for 30 or more days each in year three. Both basin climates met the biomass threshold. Neither met the establishment threshold. [The release remains open](/roadmap).

## Can either group stay ahead?

Yes. A separate comparison used the same five weather histories for each of five starting stands. Eight of the 25 runs passed. None of the stands passed under all five histories.

The last stand gave every founder enough potential light at the start. In one climate, birches arrived first and trees held the majority from day 10 through day 180. In another, shrubs held it from day 3 onward. Only two pine seeds reached that opening. One expired. The other sprouted and died from nutrient stress before forming a crown.

Fifteen runs missed succession. Nine missed establishment, including seven that also missed succession. The verifier now reports both failures together. See the [diagnostic index and review](/roadmap#plans-and-evidence) for the five stands.

## What survives twenty years?

The chart compares two archived studies, both on liquid law 4. [The drainage study](#where-do-the-nutrients-go) uses liquid law 5. Each basin starts with seven birches, seven pines, five shrubs and two carrots. Switch nutrient models and move the year slider. The five seeds are the same in both studies. Each selects weather and plant randomness. All carrot stock disappeared in the first year.

<BasinHistory />

**W4.1 kept trees alive in every basin.** In year ten the five basins held 110 trees. By year twenty, 77 trees and 266 viable tree seeds remained. Run 20261211 had 17 birches and only two seeds left for pine. All five basins lost shrub by year eleven. High-ground nutrient stocks fell at every annual check. A surviving tree population can still be shrinking.

**The three-year test asks a different question.** Can trees take over a particular clearing after pioneers have established there? Under liquid law 4 every basin met the stand-wide diversity and recruitment checks. Only 20261219 passed the clearing test. In 20261208, no tree seed landed inside the gap in those three years. In 20261220, trees shaded the area while shrubs still held most of its biomass. Trees reached the required five-day majority on day 188, eight days after the trial closed. Two other gaps recovered in year six and later lost their trees.

**Under W4**, run 20261219 had no living trees by year five, but seeds were still present. By year twenty, no tree or viable tree seed remained in any basin. Only 20261207 still had plants, with two shrubs and two shrub seeds.

Floods explain many early losses. In two groves with an outlet, oaks also disappeared without a single recorded flood death. The last oak in one grove grew from 772 to 815 units of stem biomass while its condition stayed at zero. Its soil was empty, yet it held 84 unspent nutrients. W4.1 uses the same nutrient supply for growth and stress. Free reserves can buffer a shortage. Maintaining live tissue returns nutrients to local litter, where they decay before the roots can use them again. Both groves retained oaks at year ten. See the [investigations, annual counts and limitations](/roadmap#plans-and-evidence).

## Where do the nutrients go?

A birch seed carries one unit away from its parent. If it falls on a flooded bed, that unit may return to soil where no tree can use it. If the seed leaves the map, its cost leaves with it. In the twenty-year study, 4,707 units left high ground over the map edge and 4,381 went to lower soil. Only 81 came back uphill.

We tried two changes in separate World Lab plots. One gave the valleys a lower outlet through the ridge. The other added 16 blocks of empty land around the original terrain. The same 21 founders started each trial. The gap and the reference stayed at the same world positions.

| Landscape | Flooded soil faces at year 3 | Nutrients uphill from the valley over three years | Local succession |
| --- | ---: | ---: | --- |
| Original | 1,092 | 38 | Neither seed |
| Lower outlet | 552 | 437 | 20261220 |
| More land | 1,092 | 46 | Neither seed |
| Both | 552 | 514 | 20261208 |

Flooded faces count only the original 1,458 soil faces, per run. Nutrient transfers sum both seeds and exclude the extra land. Lower ground supported trees once it drained, and those trees sent seeds back uphill. A wider landscape let plants root on the old boundary. Neither change guaranteed a tree in the clearing by day 90.

At year ten the original uplands held 1,645 and 1,583 of their starting 2,826 units. With both changes the same area held 2,695 and 2,876. All 94 remaining shrubs in the two larger landscapes grew beyond the original rectangle. An observer looking only at total population would miss that change.

**Why was the clearing hard to reach?** All five eligible clearings overlap along the north terrace. Half of each floods. In the five original histories under liquid law 5, all 35 parents in the selected reference stands died from flooding by day 44. Their trees launched 108 seeds. Nine reached the clearing and only two landed on its higher half.

Only 20261219 passed the full comparison. All five met the biomass share test, and four sustained enough established offspring. In 20261208 the third birch reached the young stage on day 121, one day after the first census. It still counts as a failure.

The wider valley also exposed a water simulation error. A pool could hold enough volume to make a route impassable even when its surface had risen by less than a millimetre. Liquid law 5 rechecks these cells and keeps pending water on its original site until settlement. See the [study, data and reproduction steps](/roadmap#plans-and-evidence).

## Where did the glade water go?

The mushroom glade on Genesis Island used to sit two metres below its lowest escape route. Raising the moss by five blocks put it half a metre above the eastern shelf. Water could flow out. All six giant mushrooms rose with the moss.

We ran both maps through ten years of the same weather, using seed 20261208 and liquid law 5. Each day we counted soil that started below 125 mm of water exposure and now met or exceeded it.

| Mean flooded area | Hollow | Terrace |
| --- | ---: | ---: |
| Glade and nearby slopes | 555 m² | 0 m² |
| Eastern shelf | 996 m² | 701 m² |
| Rest of the island | 11,768 m² | 11,401 m² |
| **Whole island** | **13,319 m²** | **12,102 m²** |

Early runoff moved some flooding east. By day 30 the island with the terrace had lost 166 plants to flooding while the original had lost 47. By day 50 the comparison had reversed. Floods killed 1,056 plants on the original map and 846 on the revised one. Both still had seven living species after ten years.

**Why are the flats still wet?** Water pours over an edge once its surface rises 375 mm above the lip. That leaves enough water behind to flood roots on a flat shelf. At year ten, 98% of newly flooded soil on the revised map had 375–378 mm of exposure. See the [paired runs and daily counts](/roadmap#plans-and-evidence). The island and the experimental basins have different terrain.

## Why do the flats stay wet?

**The ground can fill up.** Soil absorbs water and drains into shallow groundwater when there is room and the water table is low enough. Once the ground fills, it can feed water back to the surface. In the archived terrace run, 97% of the newly flooded soil at year ten had no room below or too little drop for this drainage.

**Trees drink too.** On a warm, bright day a pine can take up to 1.8 L. Sprouts and mature pines share that ceiling. Cold and shade reduce demand. Across those ten years, plants took up 0.3% of admitted rain and evaporation removed 9.6%. Most water left through the boundaries.

**A deep pit can already be full.** Runoff used to favor the deepest bed even when its water stood above a nearby outlet. Liquid law 6 compares the receiving surfaces. With the same opening island and the same rain, the newly flooded area averaged 61 m² over the first 15 days, down from 168 m². This check ends before the wet half of the year.

We also gave a small grass bank a clear path to the sea. With a level top it stayed below 125 mm of exposure for 90 days. Lowering one corner by one block let a pool form and spread. Even after 30 rainless days, the whole bank was still flooded. Lowering the global spill threshold would also drain existing lakes. [See the measurements and reproduction steps](/roadmap#plans-and-evidence).

## Will another outlet drain a shallow pool?

A drop at the edge lets water leave once the pool rises 375 mm above that edge. Plants already register flooding at 125 mm. In a dry test, a 125 mm pool beside a drop evaporated at the same rate as one behind a wall.

**Digging changes where the water goes.** A 375 L pool flooded four stone cells. Removing the wall left all four flooded. Cutting one block under the edge dried the other three cells. The channel held 94 L and the plain below received 281 L. Counting the channel and nine newly flooded cells below, the total rose to ten.

**How much can leave in one step?** Liquid law 7 corrects how much each drop can take in a step. Two dry drops sharing 100 L now get 50 L each. Pools that join carry forward the amount already released. [Read the controls and island measurements](/roadmap#plans-and-evidence).

**On Genesis Island** both laws ended day 60 with 41.5% of the initially dry soil flooded. Mean flooded area over the wet half rose 0.30% under law 7. All 19 pools covering the newly flooded ground had a lower water body downstream. None had water above its spill volume. At 94% of the flooded faces, groundwater had risen to the bed or higher.

**A millimetre can matter.** On day 39, the two runs differed by 1,161.5 m² of flooded area. Every extra cell was at 124 mm of standing water under law 6 and 125 mm under law 7.

## Can a pond disappear?

Yes. The wetland trial starts with an 8 L pond above saturated gravel. With an empty groundwater reserve, the last pool cell disappears at tick 15,000. The soil still holds water. Rain returns after tick 216,000 and a new pool reaches 632 mm at tick 219,000. In the paired run, a full reserve keeps the soil saturated throughout the dry interval.

**Depth** measures standing water. **Contact** reports whether a wettable block shares a face with liquid. Stone in the field garden can register wet contact without a root zone. Island stone has no wet contact flag. **Moisture** is the percentage of root-zone capacity filled. **Zone water** gives stored volume and capacity in mL. Surface film may still be waiting to form a pool.

| Start the viewer with | Go to tick | What to inspect |
| --- | ---: | --- |
| `-case pulse` | 33,001 | At (13, 3, 4), 32,578 mL is waiting on stone. At tick 33,005 it forms 130 mm of water. |
| `-case cover -arm treatment` | 18,000 | At (16, 6, 7), use **Other layer** to compare a dry deck with 134 mm of water below. |
| `-case island` | 3,000 | Inspect a grass block on the installed island after the first regional update. |

## Reproduce the measurements

The headless runner uses the same [scheduled Go systems](/architecture) as the viewer. Each trial needs a fresh output directory.

```sh
out="$(mktemp -d)"
mise exec -- go run ./cmd/worldlab hydrology -case irrigation -out "$out/irrigation"
mise exec -- go run ./cmd/worldlab hydrology -case wetland -out "$out/wetland"
echo "$out"
```

Compare the `plant` rows at tick 72,000 in `irrigation/control/sites.csv` and `irrigation/treatment/sites.csv`. Each run also exports regional readings, water bodies, resource budgets and a report with the seed, inputs and checkpoints. The [roadmap](/roadmap) links to the calibration tables and release checks.

### Recheck the frozen trials

For the original W4 archive use checkout `1aa7485`. The W4.1 schedule has different input digests. Set `archive` to the directory containing the **complete** saved Freeze 2 results and run the following from that checkout. The single lineage export above covers only one case.

```sh
daily="$(mktemp -d)/daily"
mise exec -- bash scripts/verify-vegetation.sh --csv-dir "$daily" "$archive"
```

The script checks frozen inputs and repeat histories, then independently scores all 11 groups. For these results it exits with status 1 because the basins failed. The review reproduced all 90,177 daily rows byte for byte without sampling another climate.

<!-- sources:worlds/fieldlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go cmd/worldlab/vegetation.go cmd/worldlab/vegetation_verify.go cmd/worldlab/vegetation_verify_gates.go scripts/verify-vegetation.sh docs/superpowers/plans/2026-12-11-world-3-calibration.md -->
