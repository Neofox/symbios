<script setup>
import { withBase } from 'vitepress'
import BasinHistory from './components/BasinHistory.vue'
import IrrigationComparison from './components/IrrigationComparison.vue'
</script>

# World Lab

<p class="lede">World Lab runs the island’s own Go systems in private, isolated worlds. It can pause, step, run thousands of times faster than real time, and jump back to an earlier tick. Nothing it does reaches the live island. Most recordings on this site come from it.</p>

The lab has two halves. A **headless runner** (`worldlab`) plays an experiment to the end and writes evidence to files or the terminal. A **3D viewer** lets you watch the same experiment and probe any bed for its exact water, soil, light and plant readings, which a creature never sees.

## The workshop by day and night

<div class="pair">
  <figure><img :src="withBase('/media/workshop-day.jpg')" alt="The creature bends over a workbench with the still and red kiln to its left, on snowy ground with water beyond." width="1280" height="720" loading="lazy" /><figcaption>Tick 71,607. The creature works on a loom while the kiln fires and the still ferments juice.</figcaption></figure>
  <figure><img :src="withBase('/media/workshop-night.jpg')" alt="A torch lights the creature’s face among the workshop stations after dark, with the loom to its left." width="1280" height="720" loading="lazy" /><figcaption>Tick 7,215,700. The last wall is up. Back beside its torch, the creature waits in 300‰ work light with no daylight.</figcaption></figure>
</div>

[Watch the kiln cycle](/recipes) from the same trip. Both stills show individual ticks, over 16 island days apart. The [camera and event record](/source/docs/superpowers/evidence/2026-12-15-w6/viewer.md.txt) identifies each shot.

## Replay the workshop

For a quick demonstration, start the runtime from the repository root with the [17-command script](/source/scripts/examples/workshop.json.txt). It gathers materials, makes a knife and workbench, then makes a stool on that bench and rests on it. Stop the runtime when finished.

```sh
SYMBIOS_STORE=memory SYMBIOS_COMMAND_FILE=scripts/examples/workshop.json \
  mise exec -- go run ./cmd/runtime
```

For the **whole trip**, run the recorded 298 commands on a fresh island. This writes a new private recording. The full check replays from spawn and tests all 68 saved intervals. Look for a zero exit, all 14 chains and cursor 14,759.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" workshop -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl \
  -out "$out/trip"
"$out/worldlab" verify-workshop -out "$out/trip"
```

To check **one saved interval**, replay the single step from 72,159 to 72,160. It emits the readiness event for load `cmd_trial0099`. This is a partial check.

```sh
"$out/worldlab" verify-workshop -out "$out/trip" -window 36
```

To **watch** the recording, start this server in the same shell. Run the pnpm command under [Try it in 3D](#try-it-in-3d) in another terminal.

```sh
"$out/worldlab" view -case workshop -results "$out/trip"
```

Open the [local workshop](http://127.0.0.1:5174/?stream=lab&quality=high&dpr=1&inspection=0), enter `71539` under **Go to tick**, choose **Go** and play at 1×. Try `72160` for readiness or `7215700` for torchlight. The [trip record](/source/docs/superpowers/evidence/2026-12-15-w6/trip.md.txt) also explains how to recreate the route from fresh observations.

## A trip from the cottage

The `home` case follows the creature through its [new home](/home). It sleeps, digs a stone out of a ruin, makes ladders, climbs the watchtower, repairs a wall, moves the table and mends the roof. The recording takes 92 commands and 68 minutes of island time. The check replays it from spawn and from each saved interval. Look for a zero exit and `verified 8 home milestones`.

```sh
"$out/worldlab" home -seed 20261207 \
  -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl \
  -out "$out/home"
"$out/worldlab" verify-home -out "$out/home"
"$out/worldlab" view -case home -results "$out/home"
```

With the server running, use the pnpm command under [Try it in 3D](#try-it-in-3d). Press `3` to go to the creature and follow it. `F` stops following and starts it again. Indoors, [the house hides it](/home#finding-it-indoors).

| Go to tick | What to watch |
| --- | --- |
| 30,000 | The creature asleep in its bed. |
| 38,876 | The first climb up the watchtower. |
| 39,246 | It steps onto the tower’s top. |
| 40,459 | It digs a block out of its own wall and builds it back. |
| 40,536 | It lifts the table, then digs the floor under it. |
| 40,893 | It replaces a roof tile from a ladder. |

The [review record](/source/docs/reviews/2026-12-21-buildings.md.txt) lists every milestone and movement.

## A year of seasons

The `seasons` case runs three years of a small purpose-built world under four seasons. Its land falls east in terraces to a sea strip. It holds a grove of broadleaf trees and pines with mushrooms beneath, a meadow of berries and shrubs, a spring-fed stream, a pond with an outlet notch and a bare slope. Each annual has a small plot on the slope’s top step, on peat. Every column has a path to the sea that never climbs, and `worldlab traps` checks it.

Record a run, then check it. The check replays every day from its saved midnight and recomputes the climate, snow, ice, frozen ground, summer drying, water and plants. Look for a zero exit. A run takes about four minutes and 1.6 GB, and its check about 25 seconds.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" vegetation -case seasons -seed 20261208 -out "$out/seasons"
"$out/worldlab" verify-seasons -out "$out/seasons"
```

To **watch** it, start this server in the same shell. It takes about a minute and a half to check the recording before it answers. Then run the pnpm command under [Try it in 3D](#try-it-in-3d) in another terminal.

```sh
"$out/worldlab" view -case seasons -arm single -seed 20261208 -results "$out/seasons/single"
```

Open the [local lab viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced), enter a tick under **Go to tick** and play at **600×** or faster. A day is 432,000 ticks, so day 98 starts at tick 42,336,000. On seed 20261208, from the autumn of year 2 to the spring of year 3:

| Go to tick | Day | What to watch |
| --- | --- | --- |
| 42,336,000 | 98, autumn day 8 | The broadleaf trees drop their leaves. |
| 44,496,000 | 103, autumn day 13 | The first snow. |
| 45,792,000 | 106, winter day 1 | The pond freezes. |
| 52,272,000 | 121, spring day 1 | The ponds thaw. |
| 54,000,000 | 125, spring day 5 | The snow melts away. |
| 54,864,000 | 127, spring day 7 | The trees leaf out. |

Seeds 20261207, 20261208, 20261211, 20261219 and 20261220 are the gate climates. Seed 20261231 was held out and run once at the end. All six pass. The [release review](/source/docs/reviews/2026-12-17-four-seasons.md.txt) has the figures, and [ADR 0022](/source/docs/adr/0022-four-seasons.md.txt) the rules.

The `island-seasons` case puts the installed island under the same climate. Since the redesign the island has that climate already.

## A year on the island

The `island` case runs the installed island for the same three years, and `verify-island` checks it: the climate, every species through every winter, spring germination, flooding and the water stocks. Look for a zero exit and `8 of 8 criteria pass`. A run takes about an hour and 770 MB.

```sh
"$out/worldlab" vegetation -case island -seed 20261207 -out "$out/island"
"$out/worldlab" verify-island -out "$out/island"
"$out/worldlab" view -case island -arm single -seed 20261207 -results "$out/island/single"
```

The island's clock opens at 06:00, so day d starts at tick d × 432,000 − 108,000. On seed 20261207, in year 2:

| Go to tick | Day | What to watch |
| --- | --- | --- |
| 27,972,000 | 65, spring day 5 | The snow melts away over two days. |
| 28,404,000 | 66, spring day 6 | The trees leaf out. |
| 36,396,000 | 84, summer day 9, noon | The driest soil of the year. |
| 41,364,000 | 96, autumn day 6 | Heavy autumn rain, with no standing water on the terraces. |
| 42,228,000 | 98, autumn day 8 | The broadleaf trees drop their leaves. |
| 44,388,000 | 103, autumn day 13 | The first snow. |
| 45,684,000 | 106, winter day 1 | The pond and the lake freeze. |

The gate climates and the held-out seed are the seasons lab's. All six pass. The [review record](/source/docs/reviews/2026-12-18-island-redesign.md.txt) has the figures, and [ADR 0023](/source/docs/adr/0023-island-redesign.md.txt) the rules.

## One dig, two outcomes

Can one dig irrigate a garden? Both runs start with the same seed, terrain and plants. In one, the gardener removes a single block from the bank. The left panel is the viewer’s probe on the carrot’s bed.

<IrrigationComparison />

## Compare two recordings

What difference did the channel make to the carrot? The quick suite records both outcomes and repeats the dug run with the dig removed. From the repository root, run the following commands in one terminal.

```sh
out=$(mktemp -d)
mise exec -- go build -o "$out/worldlab" ./cmd/worldlab
"$out/worldlab" suite -profile quick -out "$out/quick"
"$out/worldlab" view -run "$out/quick/irrigation/treatment" -compare "$out/quick/irrigation/control"
```

In a second terminal run the pnpm command under [Try it in 3D](#try-it-in-3d). Open the [local viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced). In **Compare runs**, choose **Site → Plant**. Seek to tick 20, step to 21 for the dig, then go to 25 for the first flow. Return to 20 and the later event labels disappear. Keys **1** and **2** switch runs while keeping the camera and time.

<figure><img :src="withBase('/media/w7-irrigation.png')" alt="The gardener beside the breached bank. The selected carrot has 47,608 mL of soil water in the dug run and zero in the control." width="1500" height="960" loading="lazy" /><figcaption>The same carrot bed in two recorded worlds, two hours after the start. Select a row in the comparison to plot its history.</figcaption></figure>

At tick 72,000 the difference column reads **B − A**. The intact bank leaves the carrot 47,608 mL less water in its soil. A dash means the measurement is missing or the subjects differ. A measured zero is shown as zero.

| At the carrot bed | A · Channel dug | B · Bank intact |
| --- | ---: | ---: |
| Soil water | 47,608 mL | 0 mL |
| Root uptake since opening | 384 mL | 0 mL |
| Condition | 68.7% | 46.0% |

Select a row to plot both traces on one scale. Switch to **Water** for world totals, **Weather** for regional readings or **Plants** for population and biomass. When you select a species and a region, the viewer keeps those choices as you seek and switch runs. Two regions with the same name can cover different blocks. You’ll see a difference only if their sets of ground positions match, including height.

From **Map layer** choose soil moisture. **Top surface** shows the uppermost support in each column. **Exact Y** looks underneath. In the cover experiment the plank at (16, 6, 7) is dry at tick 18,000 while the channel directly below at Y 3 carries 134 mm of water.

The quick suite also doubles the rain rate from 20 to 40 mm/h on paired loam beds. Each pulse lasts two hours, followed by two dry hours. Reducing drainage from 8 to 2 mm/h left an extra 2,875 mL and 2,750 mL respectively after drying. Both pairs retained the same amount at the end of the pulse. These are measurements of one small catchment.

Recordings keep full measurements in compressed pages. Seek directly to a later season or rewind without unpacking the run. The full suite also compresses native vegetation tables after their checks finish.

[Record a new branch or reproduce the failure](/source/docs/running.md.txt) · [W7 checks and limits](/source/docs/reviews/2026-12-20-world-lab.md.txt)

## Full suite results

All 179 runs finished with valid recordings. Of these, 175 met their criteria. The gardener who never dug the channel failed the irrigation test exactly as predicted. Three other runs failed in the forest basins.

On both basin seeds the trees never took over from the pioneer plants. Seed 20261208 also had too few established species. Repeating that seed reproduced both problems. Both forest-island seeds passed. On 21 December Jérôme closed W4 on the island, and the basins left the suite. With the [home trip](#a-trip-from-the-cottage) it now has 177 runs.

All 47 requested reproduction checks passed. The remaining 132 runs had no separate replay verdict. The [review](/source/docs/reviews/2026-12-20-world-lab.md.txt) explains the independent checks and records the storage measurements.

## Try it in 3D

From the repository root, in two terminals:

```sh
mise exec -- go run ./cmd/worldlab view -case irrigation -arm treatment
mise exec -- pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open the [local lab viewer](http://127.0.0.1:5174/?stream=lab&quality=balanced), enter a tick, select **Go**, then click a bed to probe it. Restart Go with `-arm control` and choose **Tools → Reconnect** to compare. Other cases include `pulse`, `wetland`, `island` and the vegetation trials `lineage`, `grove`, `forest-basins` and `seasons`.

## What grows back?

The orange seam sits just below the grass. The second view shows the same bank after the walker takes all three iron blocks. These are separate first-day runs from the same opening, seen through the live observer.

<div class="pair">
  <figure><img src="../superpowers/evidence/2026-12-14-w5/iron-intact.png" alt="Three orange iron blocks in the bank." loading="lazy" /><figcaption>The wall script leaves the seam intact.</figcaption></figure>
  <figure><img src="../superpowers/evidence/2026-12-14-w5/iron-depleted.png" alt="A hole in the bank where the orange seam was." loading="lazy" /><figcaption>The prospecting script leaves a hole.</figcaption></figure>
</div>

Run these headless experiments from the repository root. Each compares an uninterrupted walk with one resumed from a checkpoint. Check for a zero exit and the final `verified` lines.

```sh
mise exec -- go run ./cmd/worldlab geology -case prospect -seed 20261207
mise exec -- go run ./cmd/worldlab geology -case gather -seed 20261207
mise exec -- go run ./cmd/worldlab geology -case scarcity -seed 20261207
```

- **Prospect** follows the island walker to coal and iron. It empties a three-block iron seam and returns a season later. All three cells are still air.
- **Gather** takes one berry and six twigs and makes a stool. A separate lab world compares a finite supply with driftwood that gains one log every two simulated hours, up to two.
- **Scarcity** visits one oak daily for two years. Four visits yielded 20 twigs each and 116 found none. The final harvest grew in year two. Earlier plots flooded and lost the tree. The [evidence](/roadmap#plans-and-evidence) includes every attempt on the selected ridge.

## What changed after one dig?

Across five climates, changing 5,746 buried blocks left water and plant measurements unchanged while the grass stayed intact. Removing one grass block added 19–29 days of standing water at that spot over three years. In one peat trial a birch survived long enough to seed the clearing. The clearing met the succession criteria, but too few offspring established across the forest. That gate stayed open until Jérôme narrowed it to the island on 21 December.

To repeat that climate, allow about 5 GB. Each of the six runs must report `repeat=exact`. Check `forest` separately for the ecological result. The [comparison report](/source/docs/reviews/2026-12-14-ground-comparison.md.txt) traces the birch and lists all five seeds.

```sh
out=$(mktemp -d)
mise exec -- go run ./cmd/worldlab geology -case ecology -seed 20261219 -out "$out/20261219"
```

## Experiments on this site

| Recording | Case | What it shows |
| --- | --- | --- |
| [One load of charcoal](/recipes) | `workshop` | A loom goes up while the kiln fires. |
| [The creature’s home](/home) | `home` | Ladders, a moved table and a mended roof. |
| [Rain fills a hollow](/water#rain-fills-a-hollow) | `pulse` | Wet stone, surface film, then a pool. |
| [A channel moves water](/water#a-channel-moves-water) | `irrigation` | One dig sends water to a carrot bed. |
| [One wet season, before the redesign](/water#one-wet-season-before-the-redesign) | `island` | The old island through its first year. |
| [A day on the island](/weather#a-day-on-the-island) | `island` | Dawn to dawn, before the redesign. |
| [A cleared grove grows back](/plants#a-cleared-grove-grows-back) | `grove` | Seedlings fill a clearing beside two oaks. |
| [Why the basins no longer count](/roadmap#why-the-basins-no-longer-count) | `forest-basins` | Two closed valleys fill in the wet half. |

## Follow a carrot lineage

A 60-day trial (`lineage`) follows one carrot seed, the plant that sprouts from it and the seeds that plant releases. In a recorded run, the viewer’s **Population history** panel charts live biomass, stem count, living species and the selected species’ share. Seek back and forth to compare stages. The [W4 vegetation plan](/roadmap#plans-and-evidence) has the export and verification commands.

## What survives twenty years?

Five test basins start with the same mix: birches, pines, shrubs and carrots. Each seed picks the weather and the plants’ randomness. Move the slider to see what is left each year.

<BasinHistory />

Trees hold on in every basin. Shrubs do not last. The [roadmap](/roadmap#why-the-basins-no-longer-count) explains why the basins no longer count.

## Why did the old flats stay wet?

Because a pool kept water below its spill height, full ground could not drain, and plants drank little. The [water page](/water#why-the-old-flats-stayed-wet) shows it over a full wet season, and what the redesign changed.

<!-- sources:worlds/fieldlab/manifest.json worlds/seasonlab/manifest.json cmd/worldlab/view.go cmd/worldlab/hydrology.go cmd/worldlab/vegetation.go cmd/worldlab/workshop.go cmd/worldlab/home.go cmd/worldlab/seasons.go cmd/worldlab/seasons_criteria.go cmd/worldlab/island_verify.go -->
