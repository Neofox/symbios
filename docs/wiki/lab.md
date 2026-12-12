<script setup>
import IrrigationComparison from './components/IrrigationComparison.vue'
</script>

# World Lab

Can one dig irrigate a garden? Both runs start with the same seed, terrain and plants. In one, the gardener removes a block at **(15, 4, 7)**.

## One dig, two outcomes

Compare the bed at **(19, 3, 7)** after two simulated hours. Select a capture to enlarge it.

<IrrigationComparison />

The channel raised the carrot’s condition by **22.7 percentage points**. Root uptake shows how much of the plant’s water request the soil supplied at the last soil update. The condition score tracks the plant’s response to its surroundings. Its full life cycle is [planned for W4](/roadmap).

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

<!-- sources:worlds/fieldlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go docs/superpowers/plans/2026-12-11-world-3-calibration.md -->
