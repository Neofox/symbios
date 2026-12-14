<script setup>
import GateStatus from './components/GateStatus.vue'
import BasinTrends from './components/BasinTrends.vue'
import DrainageTrial from './components/DrainageTrial.vue'
import Clip from './components/Clip.vue'
import { withBase } from 'vitepress'
</script>

# Roadmap

<p class="lede">The plan is to finish the world first, so it lives on its own: seasons, weather, water, soil and plants. Then deepen its materials and crafting. Only then give the creature a mind. Phases are called W0 to W7.</p>

## Where things stand

<div class="phases">
  <div class="done"><strong>W0</strong><span>Water</span></div>
  <div class="done"><strong>W1</strong><span>Durable world</span></div>
  <div class="done"><strong>W2</strong><span>Weather</span></div>
  <div class="done"><strong>W3</strong><span>Soil and hydrology</span></div>
  <div class="open"><strong>W4</strong><span>Vegetation · gate open</span></div>
  <div class="ongoing"><strong>W5</strong><span>Geology · settings frozen</span></div>
  <div class="hold"><strong>W6</strong><span>Crafting depth</span></div>
  <div class="ongoing"><strong>W7</strong><span>World Lab · ongoing</span></div>
</div>

**The island has finite veins.** The scripted creature spotted coal in limestone and iron in granite. It emptied one iron seam and found the same cut a season later. In [World Lab](/lab#what-grows-back), an oak produced more twigs after harvest. The geology settings are frozen for comparison. The phase still needs its ecological measurements and final review.

**The W4 vegetation gate stays open.** The island keeps its mix of species, but trees rarely reclaim a cleared gap in the test basins in time. We’ll compare how long the ground stays flooded and whether trees return before considering any changes to the ecology.

## Why the gate is still open

<GateStatus />

Three things work against the trees in the basins.

**The basins flood.** They are closed valleys with no outlet to the sea. Every wet season the valley floors fill and stay wet, and parent trees near the gap drown before they seed.

<Clip src="/media/basins-flood.mp4" poster="/media/basins-flood.jpg" alt="Two test basins seen from above every three days through their first year. In the wet half, water fills both valley floors.">

The test basins (`-case forest-basins -seed 20261208`) at noon every three days through the first year.

</Clip>

The same thing happens on low, flat ground across the island:

<div class="pair">
  <figure><img :src="withBase('/media/map-dry.jpg')" alt="Genesis Island from above on a dry day." loading="lazy" /><figcaption>Day 10 on the installed island.</figcaption></figure>
  <figure><img :src="withBase('/media/map-wet.jpg')" alt="The same view late in the wet season, with standing water on low ground." loading="lazy" /><figcaption>Day 58, same camera. More on the <a href="./water#one-wet-season">water page</a>.</figcaption></figure>
</div>

**Seeds drain nutrients off the high ground.** A seed carries nutrients with it. On a slope, more seeds land downhill than uphill, and some leave the map. Trees survive for twenty years, but the uplands slowly empty.

<BasinTrends />

**Few clearings can work.** Every eligible clearing sits on the same flood-prone terrace, and few seeds reach it in time.

Draining the valleys and widening the map, in separate experiment plots, kept the uplands stocked. It did not guarantee a tree in the gap. The release rules stay as written, so a changed test terrain cannot count as a pass.

<DrainageTrial />

## What comes next

| Area | Today | Next proof |
| --- | --- | --- |
| Ecology | Plants live on their own. The basin gate is open. | Measure flooding and succession against the original ground. Keep the W4 criteria fixed. |
| Persistence | PostgreSQL and the file store save events, commands and checkpoints together. A restart replays to the same state. | A recoverable seven-day run on the host machine. |
| World Lab | Probes, pause, step, speed-up, replay and population charts. | Charts for every field and forks of any run. |
| Creature | Sees local cues and runs scripted actions. A standalone Mind can propose plans. | A self-chosen goal that survives a restart and guides another action. |
| Observer | The island and creature render live from the stream. | Show what happened since a visit, and the creature’s intentions and journal. |
| Sensors | Telemetry contracts exist. | Real sensor input with a smooth fallback when it goes stale. |

Beyond Genesis, the cognitive design explores discovery, invention, teaching between creatures and shared culture. That order is provisional.

## Plans and evidence

Full measurements, reproduction steps and decisions live in these documents.

<!--@include: ./.generated/references.md-->
