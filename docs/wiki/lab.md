<script setup>
import BasinHistory from './components/BasinHistory.vue'
import IrrigationComparison from './components/IrrigationComparison.vue'
</script>

# World Lab

<p class="lede">World Lab runs the island’s own Go systems in private, isolated worlds. It can pause, step, run thousands of times faster than real time, and jump back to an earlier tick. Nothing it does reaches the live island. Most recordings on this site come from it.</p>

The lab has two halves. A **headless runner** (`worldlab`) plays an experiment to the end and writes CSV and JSON. A **3D viewer** lets you watch the same experiment and probe any bed for its exact water, soil, light and plant readings, which a creature never sees.

## One dig, two outcomes

Can one dig irrigate a garden? Both runs start with the same seed, terrain and plants. In one, the gardener removes a single block from the bank. The left panel is the viewer’s probe on the carrot’s bed.

<IrrigationComparison />

## Try it in 3D

From the repository root, in two terminals:

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [local lab viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced), enter a tick, select **Go**, then click a bed to probe it. Restart Go with `-arm control` and choose **Tools → Reconnect** to compare. Other cases include `pulse`, `wetland`, `island` and the vegetation trials `lineage`, `grove` and `forest-basins`.

## Experiments on this site

| Recording | Case | What it shows |
| --- | --- | --- |
| [Rain fills a hollow](/water#rain-fills-a-hollow) | `pulse` | Wet stone, surface film, then a pool. |
| [A channel moves water](/water#a-channel-moves-water) | `irrigation` | One dig sends water to a carrot bed. |
| [One wet season](/water#one-wet-season) | `island` | The installed island through its first year. |
| [A day on the island](/weather#a-day-on-the-island) | `island` | Dawn to dawn. |
| [A cleared grove grows back](/plants#a-cleared-grove-grows-back) | `grove` | Seedlings fill a clearing beside two oaks. |
| [Why the gate is still open](/roadmap#why-the-gate-is-still-open) | `forest-basins` | Two closed valleys fill in the wet half. |

## Follow a carrot lineage

A 60-day trial (`lineage`) follows one carrot seed, the plant that sprouts from it and the seeds that plant releases. In a recorded run, the viewer’s **Population history** panel charts live biomass, stem count, living species and the selected species’ share. Seek back and forth to compare stages. The [W4 vegetation plan](/roadmap#plans-and-evidence) has the export and verification commands.

## What survives twenty years?

Five test basins start with the same mix: birches, pines, shrubs and carrots. Each seed picks the weather and the plants’ randomness. Move the slider to see what is left each year.

<BasinHistory />

Trees hold on in every basin. Shrubs do not last. The [roadmap](/roadmap#why-the-gate-is-still-open) explains why that is not yet a pass.

## Why do the flats stay wet?

Because a pool keeps water below its spill height, full ground cannot drain, and plants drink little. The [water page](/water#why-low-ground-stays-wet) shows it over a full wet season.

<!-- sources:worlds/fieldlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go cmd/worldlab/vegetation.go -->
