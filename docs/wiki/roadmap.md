<script setup>
import GateStatus from './components/GateStatus.vue'
import BasinTrends from './components/BasinTrends.vue'
import DrainageTrial from './components/DrainageTrial.vue'
import Clip from './components/Clip.vue'
import { withBase } from 'vitepress'
</script>

# Roadmap

<p class="lede">The creature can now build a workshop and grow its own supplies. Four real seasons are done in World Lab, and the island is next to be reshaped for them. The basin trials still need to show that forests can replace lost trees. The creature’s own plans and memories come later.</p>

## Where things stand

<div class="phases">
  <div class="done"><strong>W0</strong><span>Water</span></div>
  <div class="done"><strong>W1</strong><span>Durable world</span></div>
  <div class="done"><strong>W2</strong><span>Weather</span></div>
  <div class="done"><strong>W2.1</strong><span>Four seasons · in World Lab</span></div>
  <div class="done"><strong>W3</strong><span>Soil and hydrology</span></div>
  <div class="open"><strong>W4</strong><span>Vegetation · gate open</span></div>
  <div class="done"><strong>W5</strong><span>Geology · effects measured</span></div>
  <div class="done"><strong>W6</strong><span>Workshop · 14 chains verified</span></div>
  <div><strong>Island</strong><span>Redesign · next</span></div>
  <div class="ongoing"><strong>W7</strong><span>World Lab · ongoing</span></div>
</div>

**Four real seasons, in World Lab.** The year keeps its 60 days, with four 15-day seasons: spring, a dry and hot summer, a wet autumn, and a cold, snowy winter. Snow piles up and melts in spring. Ponds and the ground freeze, broadleaf trees go bare while pines stay green, and perennials sleep through the frost. A small lab world passed its independent check over three years on five climates, and on a sixth held back until the end. Jérôme approved the look in the viewer, the final review is closed, and a last cleanup made frozen ponds show their snow and creatures step off thawing ice onto the shore. The island is next: it keeps its old climate until it is reshaped so that water drains instead of pooling. [Watch a year](/lab#a-year-of-seasons) · [W2.1 review](/source/docs/reviews/2026-12-17-four-seasons.md.txt) · [ADR 0022](/source/docs/adr/0022-four-seasons.md.txt)

**While the kiln fired, the creature built a loom and a mill.** It came back for the charcoal, used it to smelt iron and made a pick. Later it dug coal and ore for an axe. [Watch the kiln cycle](/recipes) or [replay the trip](/lab#replay-the-workshop).

The [verified trip](/source/docs/superpowers/evidence/2026-12-15-w6/trip.md.txt) began with three berries and two carrot seeds. The script gathered wild seeds early, grew flax and wheat, and built the last wall by torchlight. The verifier replayed all 297 commands from spawn and checked 65 saved intervals.

**The island has finite veins.** The scripted creature spotted coal in limestone and iron in granite. It emptied one iron seam and found the same cut a season later. In [World Lab](/lab#what-grows-back), an oak produced more twigs after harvest.

## Six ingredients on the south trail

On a separate ten-command walk, the creature heads south from home. Under a single tree it gathers three mushrooms. In the meadow to the west it picks three herbs. Farther down the trail, it takes four seeds from a flax plant and clears that plant for three units of fibre. It does the same with wheat, taking four seeds and three units of grain.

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
| Climate | The island has two seasons that barely differ. Four seasons with snow, ice, frozen ground, dormancy and bare trees pass their [three-year check](/lab#a-year-of-seasons) in World Lab (W2.1, done). | The redesigned island moves to four seasons. |
| Ecology | Plants live on their own. The basin gate is open. | On a redesigned island under four seasons, every species survives each year, and flooding stays minimal. |
| Crafting | All fourteen chains passed on one fresh island. [W6 review and checks](/source/docs/reviews/2026-12-15-workshop.md.txt) | In the creature phase, see whether it returns to a project of its own choosing. |
| Persistence | PostgreSQL and the file store use [checkpoint 18](/architecture#what-survives-a-restart) to preserve pending actions and station jobs. The island's checkpoint stays near 130 KB through its first day and peaks near 230 KB by day three. | A recoverable seven-day run on the host machine. |
| World Lab | Probes, population charts and [workshop replay](/lab#replay-the-workshop) from saved intervals. | Charts for every field and forks of any run. |
| Creature | Sees local cues and runs scripted actions. A standalone Mind can propose plans. | A self-chosen goal that survives a restart and guides another action. |
| Observer | The island and creature render live from the stream. | Show what happened since a visit, and the creature’s intentions and journal. |
| Sensors | Telemetry contracts exist. | Real sensor input with a smooth fallback when it goes stale. |

Beyond Genesis, the cognitive design explores discovery, invention, teaching between creatures and shared culture. That order is provisional.

## Plans and evidence

Full measurements, reproduction steps and decisions live in these documents.

<!--@include: ./.generated/references.md-->
