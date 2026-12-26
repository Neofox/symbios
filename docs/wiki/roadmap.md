<script setup>
import GateStatus from './components/GateStatus.vue'
import BasinTrends from './components/BasinTrends.vue'
import DrainageTrial from './components/DrainageTrial.vue'
import Clip from './components/Clip.vue'
import { withBase } from 'vitepress'
</script>

# Roadmap

<p class="lede">The creature can now build a workshop and grow its own supplies. The island has been reshaped for four real seasons and passed its three-year check. The world phases are complete: forests replace lost trees on the island, and the test basins no longer count. The creature now has a [home made of blocks](/home), with ladders to climb, a lamp that lights the room at dusk, and [sheep and rabbits](/animals) for neighbours. Its own plans and memories come next, in a phase still being scoped.</p>

## Where things stand

<div class="phases">
  <div class="done"><strong>W0</strong><span>Water</span></div>
  <div class="done"><strong>W1</strong><span>Durable world</span></div>
  <div class="done"><strong>W2</strong><span>Weather</span></div>
  <div class="done"><strong>W2.1</strong><span>Four seasons · in World Lab</span></div>
  <div class="done"><strong>W3</strong><span>Soil and hydrology</span></div>
  <div class="done"><strong>W4</strong><span>Vegetation · closed on the island</span></div>
  <div class="done"><strong>W5</strong><span>Geology · effects measured</span></div>
  <div class="done"><strong>W6</strong><span>Workshop · 14 chains verified</span></div>
  <div class="done"><strong>W2.2</strong><span>Island redesign · four seasons</span></div>
  <div class="done"><strong>W7</strong><span>World Lab · 177-run suite</span></div>
  <div class="done"><strong>Home</strong><span>Cottage and ladders</span></div>
  <div class="done"><strong>Light</strong><span>Clouds, dusk and lamps</span></div>
  <div class="done"><strong>Animals</strong><span>Sheep and rabbits</span></div>
</div>

**Living landmarks and salvage.** The [hive, giant mushrooms and flower banks](/actions#the-hive-and-the-wreck) grow new crops. The creature can search the wreck before taking it apart. Every placed scenery kind now grows or yields salvage. The three-year study below covers the earlier island design.

**There is more to find, to keep and to look at.** Something small lies about most mornings, and now and then a bottle with a letter in it. The creature can keep things in a [chest](/recipes#chest), write a [book](/recipes#book) page by page and build in [six colours](/recipes#colours). The [sky](/weather#things-to-see-in-the-sky) has rainbows, fog, thunder, shooting stars and northern lights, and a house opens when you follow the creature into it. [Record](/source/docs/adr/0034-chests-finds-books-and-the-sky.md.txt)

**A little boat may come.** It lies on the beach for a day, wants something from the island, and [gives something rare for it](/actions#the-little-boat). [Record](/source/docs/adr/0037-a-boat-that-trades.md.txt)

**Things want looking after.** Tools wear out, and fresh food goes off unless it is dried or salted. On the headland stands the stump of an old lighthouse, which the creature can [build up again](/actions#the-old-lighthouse) over many days, until it shines by night. Riddles on maps lead to hidden boxes, and four [hens](/animals#hens-and-eggs) lay eggs. [Record](/source/docs/adr/0036-things-that-want-looking-after.md.txt)

**A dog may turn up.** It comes ashore one morning, keeps its distance, and can be won over with patience, food and play. A friend follows, sleeps beside the bed and brings things. And the creature can build a [stove](/recipes#stove) for its room, as it asked for in a letter. [Record](/source/docs/adr/0035-a-dog-and-a-stove.md.txt)

**It really gets hungry, thirsty and tired.** Its hands see to that in passing, and nothing bad ever comes of it. The whole island has [one weather](/weather), and in winter it breaks a hole in the ice to drink. [Record](/source/docs/adr/0032-needs-and-one-weather.md.txt)

**The creature has a mind, and you can write to it.** It named itself, thinks aloud and picks its own projects. It can [write, paint, carve and play the flute](/actions), and build houses with doors and windows. When it misses something it posts a letter in the box by the cottage. Your answer rings the bell, and it reads it when it likes. A letter is never an order. You can revisit a finished performance in the [Songbook](/actions#songbook) and keep a copy. The creature can save its own scores on its computer and send a tune in a letter.

**It takes time off.** After some twenty busy minutes it sits down, takes a nap or goes [fishing](/actions), and no thought comes until that is over. It feels the cold: a house keeps the wind out, a bed is warm, and a [campfire](/recipes#campfire) is warmer.

**The island has company.** Five sheep and six rabbits live by the sun, watch the creature and give wool. They change nothing else: the island ran for ten days with and without them, and the rest of it stayed the same. [Sheep and rabbits](/animals) · [ADR 0027](/source/docs/adr/0027-animals.md.txt)

**Light and sky.** Cloud shadows drift with the world's own weather, dusk is warm, and the lantern really lights the cottage: its light falls through the panes and the open door, and never through a wall. [Record](/source/docs/superpowers/evidence/2026-12-23-plan7/look.md.txt) · [ADR 0026](/source/docs/adr/0026-light-and-sky.md.txt)

**More to make.** The creature can furnish a home and cook: a [bed](/recipes#bed), a [table](/recipes#table), a [door](/recipes#door), a [lantern](/recipes#lantern), soup, tea and pies, and felt from the sheep's wool.

**A home made of blocks.** The cabin is gone. In its place stands a cottage the creature can live in, take apart and repair. The ruins and large rocks are blocks too. The creature can make ladders, stand on them and work from them, and it can pick up what it placed. A [recorded trip](/lab#a-trip-from-the-cottage) does all of this and passes its check. The long checks on the changed island are in the [gate record](/source/docs/superpowers/evidence/2026-12-21-plan6/gate.md.txt). [The creature’s home](/home) · [Review](/source/docs/reviews/2026-12-21-buildings.md.txt) · [ADR 0025](/source/docs/adr/0025-buildings-ladders-pick-up.md.txt)

**Four real seasons, in World Lab.** The year keeps its 60 days, with four 15-day seasons: spring, a dry and hot summer, a wet autumn, and a cold, snowy winter. Snow piles up and melts in spring. Ponds and the ground freeze, broadleaf trees go bare while pines stay green, and perennials sleep through the frost. A small lab world passed its independent check over three years on five climates, and on a sixth held back until the end. Jérôme approved the look in the viewer, the final review is closed, and a last cleanup made frozen ponds show their snow and creatures step off thawing ice onto the shore. [Watch a year](/lab#a-year-of-seasons) · [W2.1 review](/source/docs/reviews/2026-12-17-four-seasons.md.txt) · [ADR 0022](/source/docs/adr/0022-four-seasons.md.txt)

**The island, redesigned for four seasons.** Same places, new shapes: every slope steps down to a channel or the sea, and no hollow traps water. Three new water rules help. Rain sheets on terraces pour off their edge, groundwater drains sideways into channels and lakes, and leafy plants draw extra water in warm sun. Over three years on five climates, and on a sixth held back until the end, all 14 species came back every year, and flooding never covered more than 2 of 157,512 beds. The upper step of a terrace still dries in summer. Jérôme approved the look, the gate and the merge. [Watch a year](/lab#a-year-on-the-island) · [Review](/source/docs/reviews/2026-12-18-island-redesign.md.txt) · [ADR 0023](/source/docs/adr/0023-island-redesign.md.txt)

<figure><img :src="withBase('/media/island-map.png')" alt="The redesigned island from above: grey ridges and the quarry in the north, the lake in the north-east, streams running south through terraced fields to sand beaches, and forest in the west." width="1024" height="1024" loading="lazy" /><figcaption>The redesigned island from above, drawn from its committed blocks by <code>go run ./tools/islandmap -world worlds/island -png &lt;file&gt;</code>.</figcaption></figure>

**While the kiln fired, the creature built a loom and a mill.** It came back for the charcoal, used it to smelt iron and made a pick. Later it dug coal and ore for an axe. [Watch the kiln cycle](/recipes) or [replay the trip](/lab#replay-the-workshop).

The [verified trip](/source/docs/superpowers/evidence/2026-12-15-w6/trip.md.txt) began with three berries and two carrot seeds. The script gathered wild seeds early, grew flax and wheat, and built the last wall by torchlight. On the redesigned island the verifier replayed all 298 commands from spawn and checked 68 saved intervals.

**The island has finite veins.** The scripted creature spotted coal in limestone and iron in granite. It emptied one iron seam and found the same cut a season later. In [World Lab](/lab#what-grows-back), an oak produced more twigs after harvest.

## Six ingredients near home

On a separate ten-command walk, the creature heads north from home. It picks three herbs, then gathers three mushrooms. Farther on, it takes four seeds from a flax plant and clears that plant for three units of fibre. It does the same with wheat, taking four seeds and three units of grain.

By tick **2,831**, the creature held all six items. The [harvest record](/source/docs/superpowers/evidence/2026-12-15-pre-w6/walk.md.txt) shows what left each plant and what reached inventory. Repeat the [ten commands](/source/docs/superpowers/evidence/2026-12-15-pre-w6/walk.jsonl.txt) in World Lab with the installed seed.

```sh
go run ./cmd/worldlab geology -case crops -seed 20261207
```

## Why the basins no longer count

**W4 closed on 21 December, on the island.** The forest check passes on the redesigned island, where trees take over a cleared gap and several species raise offspring. It never passed in the test basins: in [five climates](/lab#what-changed-after-one-dig), only one of ten cuts led to a clearing that met the succession criteria, and none of the 30 runs passed the full forest check. Jérôme ruled that the basin map cannot work, so it stays in World Lab as an experiment outside the gate.

<GateStatus />

Three things work against the trees in the basins.

**The basins flood.** They are closed valleys with no outlet to the sea. Every wet season the valley floors fill and stay wet, and parent trees near the gap drown before they seed.

<Clip src="/media/basins-flood.mp4" poster="/media/basins-flood.jpg" alt="Two test basins seen from above every three days through their first year. In the wet half, water fills both valley floors.">

The test basins (`-case forest-basins -seed 20261208`) at noon every three days through the first year.

</Clip>

The same thing happened on low, flat ground across the island before its redesign:

<div class="pair">
  <figure><img :src="withBase('/media/map-dry.jpg')" alt="Genesis Island from above on a dry day." loading="lazy" /><figcaption>Day 10 on the island before its redesign.</figcaption></figure>
  <figure><img :src="withBase('/media/map-wet.jpg')" alt="The same view late in the wet season, with standing water on low ground." loading="lazy" /><figcaption>Day 58, same camera. More on the <a href="./water#one-wet-season-before-the-redesign">water page</a>.</figcaption></figure>
</div>

**Seeds drain nutrients off the high ground.** A seed carries nutrients with it. On a slope, more seeds land downhill than uphill, and some leave the map. Trees survive for twenty years, but the uplands slowly empty.

<BasinTrends />

**Few clearings can work.** Every eligible clearing sits on the same flood-prone terrace, and few seeds reach it in time.

Draining the valleys and widening the map, in separate experiment plots, kept the uplands stocked. It did not guarantee a tree in the gap. A changed test terrain could not count as a pass, so the basins were dropped from the gate instead. That leaves the forest proven only on the island it was tuned on.

<DrainageTrial />

## What comes next

| Area | Today | Next proof |
| --- | --- | --- |
| Climate | Four seasons with snow, ice, frozen ground, dormancy and bare trees pass their [three-year check](/lab#a-year-of-seasons) in World Lab (W2.1) and on the [redesigned island](/lab#a-year-on-the-island). | None pending. Jérôme approved the island’s look, gate and merge on 19 December. |
| Ecology | Plants live on their own. On the redesigned island every species survives each year, and flooding stays under 0.01% of the ground. W4 closed on the island; the test basins [no longer count](#why-the-basins-no-longer-count). | None in the world phase. |
| Home | A cottage of blocks, ladders, and furniture that can be picked up. The [home trip](/lab#a-trip-from-the-cottage) passes. | The remaining checks in the [gate record](/source/docs/superpowers/evidence/2026-12-21-plan6/gate.md.txt), then light and sky (block world plan 7). |
| Crafting | All fourteen chains passed on one fresh island. [W6 review and checks](/source/docs/reviews/2026-12-15-workshop.md.txt) | In the creature phase, see whether it returns to a project of its own choosing. |
| Persistence | PostgreSQL and the file store use [checkpoint 23](/architecture#what-survives-a-restart) to preserve pending actions and station jobs. The redesigned island's checkpoint is about 125 KB at tick 51,000 and 192 KB at tick 420,000. | A recoverable seven-day run on the host machine. |
| World Lab | [Compare two recordings](/lab#compare-two-recordings), edit future inputs in a fork and inspect ten map layers. All [179 W2–W6 trajectories](/lab#full-suite-results) finished. Without the basins and with the home trip, the suite now has 177 runs. | Use the suite as the regression check for the creature phase. |
| Creature | A mind of its own leads it: thoughts, projects, skills, memories, works and letters. It keeps them through a crash and on a new island, and has a small computer to itself. | A day on the real models, measured. |
| Observer | The island and creature render live from the stream. | Show what happened since a visit, and the creature’s intentions and journal. |
| Sensors | Telemetry contracts exist. | Real sensor input with a smooth fallback when it goes stale. |

Beyond Genesis, the cognitive design explores discovery, invention, teaching between creatures and shared culture. That order is provisional.

## Plans and evidence

Full measurements, reproduction steps and decisions live in these documents.

<!--@include: ./.generated/references.md-->
