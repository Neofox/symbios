<script setup>
import BasinHistory from './components/BasinHistory.vue'
import IrrigationComparison from './components/IrrigationComparison.vue'
</script>

# World Lab

Can one dig irrigate a garden? Both runs start with the same seed, terrain and plants. In one, the gardener removes a block at **(15, 4, 7)**.

## One dig, two outcomes

Compare the bed at **(19, 3, 7)** after two simulated hours. Select a capture to enlarge it.

<IrrigationComparison />

## Try it in 3D

From the repository root, run these commands in separate terminals after installing the workspace dependencies.

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
```

```sh
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [local lab viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced). Enter a tick, select **Go**, then pick a bed to inspect it. Restart the Go process with `-arm control` and choose **Tools → Reconnect** to compare. The lab runs on loopback, separate from the live island.

## Follow a carrot lineage

A 60-day trial follows one carrot seed, the plant that sprouts from it and a seed that plant releases. In a recorded run, **Population history** charts live biomass, stem count, number of living species and the selected species’ share of live mass. Seek back and forth to compare stages. The [W4 vegetation plan](/roadmap#plans-and-evidence) holds the export and verification commands.

## What survives twenty years?

Each basin starts with seven birches, seven pines, five shrubs and two carrots. Move the year slider. The five seeds select weather and plant randomness.

<BasinHistory />

Floods explain many early losses. Seeds carry nutrients away from high ground, and some leave the map. See the [nutrient and transport studies](/roadmap#plans-and-evidence) for the counts.

## Why do the flats stay wet?

Water pours over an edge only once its surface rises well above the lip. That leaves enough water behind to flood roots on a flat shelf. When the ground below is full and the water table is high, the soil cannot take more. Plants drink little compared with what the island exports to the sea. See the [water balance and shallow pool studies](/roadmap#plans-and-evidence).

<!-- sources:worlds/fieldlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go cmd/worldlab/vegetation.go -->
