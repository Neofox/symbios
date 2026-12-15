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
  <div class="done"><strong>W5</strong><span>Geology · effects measured</span></div>
  <div class="ongoing"><strong>W6</strong><span>Workshop · trip verified</span></div>
  <div class="ongoing"><strong>W7</strong><span>World Lab · ongoing</span></div>
</div>

**The creature built a workshop.** From three berries and two carrot seeds it gathered materials for five stations, grew flax and wheat and built its last wall by torchlight. [Watch it leave a firing kiln](/recipes) or [replay all fourteen chains](/lab#replay-the-workshop) on one island. This scripted trip tests what the world permits. The creature’s own choices come later.

**The island has finite veins.** The scripted creature spotted coal in limestone and iron in granite. It emptied one iron seam and found the same cut a season later. In [World Lab](/lab#what-grows-back), an oak produced more twigs after harvest.

## Six ingredients on the south trail

The creature walks south from home. Under a single tree it gathers three mushrooms. In the meadow to the west it picks three herbs. Farther down the trail, it takes four seeds from a flax plant and clears that plant for three units of fibre. It does the same with wheat, taking four seeds and three units of grain.

<div class="pair">
  <figure><img src="../superpowers/evidence/2026-12-15-pre-w6/mushroom.png" alt="Red caps growing in the shade below a tree." loading="lazy" /><figcaption>Four mushroom plants share one tree’s shade.</figcaption></figure>
  <figure><img src="../superpowers/evidence/2026-12-15-pre-w6/fields.png" alt="A trail separates blue flax on the left from golden wheat on the right." loading="lazy" /><figcaption>Nine flax plants west of the trail, eleven wheat plants east.</figcaption></figure>
</div>

By tick **2,031**, the creature held all six items. The [harvest record](/source/docs/superpowers/evidence/2026-12-15-pre-w6/walk.md.txt) shows what left each plant and what reached inventory. Repeat the [ten commands](/source/docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl.txt) in World Lab with the installed seed.

```sh
go run ./cmd/worldlab geology -case crops -seed 20261207
```

## Why the gate is still open

**The W4 vegetation gate stays open.** In [five climates](/lab#what-changed-after-one-dig), only one of ten cuts led to a clearing that met the succession criteria. None of the 30 runs passed the full forest check.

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
| Ecology | Plants live on their own. The basin gate is open. | Show clearing recovery and established offspring under the original W4 criteria. |
| Crafting | One [verified trip](/source/docs/superpowers/evidence/2026-12-15-w6/trip.md.txt) covers all fourteen chains, including cloth, bread and dye. | Complete the W6 release checks and whole-branch review. |
| Persistence | PostgreSQL and the file store use [checkpoint 16](/architecture#what-survives-a-restart) to preserve pending actions and station jobs. | A recoverable seven-day run on the host machine. |
| World Lab | Probes, population charts and [workshop replay](/lab#replay-the-workshop) from saved intervals. | Charts for every field and forks of any run. |
| Creature | Sees local cues and runs scripted actions. A standalone Mind can propose plans. | A self-chosen goal that survives a restart and guides another action. |
| Observer | The island and creature render live from the stream. | Show what happened since a visit, and the creature’s intentions and journal. |
| Sensors | Telemetry contracts exist. | Real sensor input with a smooth fallback when it goes stale. |

Beyond Genesis, the cognitive design explores discovery, invention, teaching between creatures and shared culture. That order is provisional.

## Plans and evidence

Full measurements, reproduction steps and decisions live in these documents.

<!--@include: ./.generated/references.md-->
