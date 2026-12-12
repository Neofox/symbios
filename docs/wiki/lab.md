<script setup>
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

Choose **Tools → Reconnect**. Pick a bed, expand the ecology charts and seek to a recorded sample. The charts show live biomass, stem count, number of living species and the selected species’ share of live mass. Switching regions changes the sample area. A vacant bed can still have seeds or litter.

| Tick | Supporting block | What changed with seed 20261208 |
| ---: | --- | --- |
| 495,000 | (18, 4, 10) | The opening seed sprouted. |
| 5,640,000 | (18, 4, 10) | The first plant bore a crop. |
| 6,504,000 | (18, 4, 10) | The parent withered and released seeds. |
| 6,954,000 | (20, 4, 8) | Its tracked child sprouted on a different bed. |
| 12,090,000 | (20, 4, 8) | That child fruited. |
| 12,954,000 | (20, 4, 8) | The child released its own seeds. |
| 22,674,000 | (21, 4, 7) | The next tracked seed expired without sprouting. |

Nine seeds germinated across the plot. At day 60, no live carrot or viable seed remained. Decomposition returned 1,501 nutrient units to soil. Read `lineage.jsonl` for the tracked family and `causes.csv` for the wider plot. Family success did not guarantee continued occupation.

The same commands work for `grove` with arm `both`. The grove takes longer and needs several gigabytes. At tick 181 the last clearance leaves a vacant bed at (11, 4, 11). Watch for a new owner and compare incident light with the light that reaches it beneath the canopy. The [roadmap](/roadmap) links to the five grove comparisons and the independent basin and island runs.

## Can trees return too quickly?

The forest trials also check which species get there first. The test opening must spend five consecutive days with more than half its live mass in pioneering shrubs or berries, followed by five days with a tree majority. The first held-out island in Freeze 1 failed this check even though new trees eventually covered all 64 faces. A maple sprouted before the first shrub. On day 32, when pioneers had their largest share, they held 53 of 485 units of live mass. Trees led every day the gap was occupied.

A separate technical limit stopped one shrub seed from entering an already crowded bed elsewhere on that island. The first run remains a failed experiment. In Freeze 2, pioneer seeds stay viable for 18.75 days and mature trees need 144 productive hours before a crop. The same historical seed now passes the check. [New forest trials](/roadmap) use fresh seeds.

## When seeds cannot take root

In the second validation, two independent basin runs with seed 20261208 told the same story. Flooding killed the nearby birches before they released a crop. The pines scattered 16 seeds, all outside the gap or off the map. One later birch seed from another stand reached the gap at tick 32,469,000.

Its bed at (8, 7, 2) was vacant, with suitable soil and at most 4 mm of water. It accumulated enough suitable time to sprout. But a sprout needs a 2 × 2 footprint. Neighboring shrubs occupied part of that space on every attempt, including one tick when a new shrub took the adjoining spot first. The seed was still in the soil at the end of year three.

On the same terrain with seed 20261220 two birches did sprout in the gap. New crowns covered at least 26 of 64 faces for ten days. Across the entire landscape, only shrub had at least three established offspring at both year ends. [The release remains open](/roadmap).

## Can either group stay ahead?

Yes. A separate comparison used the same five weather histories for each of five starting stands. Eight of the 25 runs passed. None of the stands passed under all five histories.

The last stand gave every founder enough potential light at the start. In one climate, birches arrived first and trees held the majority from day 10 through day 180. In another, shrubs held it from day 3 onward. Only two pine seeds reached that opening. One expired. The other sprouted and died from nutrient stress before forming a crown.

The gate still requires five consecutive days of pioneer dominance followed by five consecutive days of tree dominance. Finishing a three-year run with balanced water, nutrients and biomass is one part of that test. [W4 remains open](/roadmap).

## Can a pond disappear?

Yes. The wetland trial starts with an 8 L pond above saturated gravel. With an empty groundwater reserve, the last pool cell disappears at tick 15,000. The soil still holds water. Rain returns after tick 216,000 and a new pool reaches 632 mm at tick 219,000. In the paired run, a full reserve keeps the soil saturated throughout the dry interval.

**Depth** measures standing water. **Contact** tells you whether liquid touches a block. **Moisture** measures the water held in a root zone. Stone can be wet without having a root zone. Surface film can also be waiting to become a pool. These readings can change independently.

| Start the viewer with | Go to tick | What to inspect |
| --- | ---: | --- |
| `-case pulse` | 33,001 | At (13, 3, 4), 32,578 mL is waiting on stone for one tick. |
| `-case cover -arm treatment` | 18,000 | At (16, 6, 7), use **Other layer** to compare a dry deck with 143 mm of water below. |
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

<!-- sources:worlds/fieldlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go cmd/worldlab/vegetation.go cmd/worldlab/vegetation_verify.go docs/superpowers/plans/2026-12-11-world-3-calibration.md -->
