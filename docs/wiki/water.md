<script setup>
import WaterCycle from './components/WaterCycle.vue'
import Clip from './components/Clip.vue'
import FloodYear from './components/FloodYear.vue'
import BreachReplay from './components/BreachReplay.vue'
import { withBase } from 'vitepress'
</script>

# Water

<p class="lede">Every drop on the island is counted. Rain enters the ground, soaks in or runs off, gathers in hollows and leaves over a lip or into the sea. Go balances the books at every step, so water is never created or lost by accident.</p>

## Where a raindrop goes

<WaterCycle />

## Rain fills a hollow

<Clip src="/media/rain-pulse.mp4" poster="/media/rain-pulse.jpg" alt="A stone hollow in steady rain darkens as it gets wet, then fills with a pool.">

A steady storm over a stone hollow in World Lab (`-case pulse`). The stone gets wet first and water collects as a surface film. When enough has gathered, a pool appears and keeps rising.

</Clip>

Stone holds no water for roots, so all the rain runs off. Soil absorbs part of it first. Each material has its own capacity and soaking rate, listed under [root zones](/world#root-zones).

## One litre at a time

To draw a litre, the creature picks a visible surface cell and its pool within 2.5 m. To drink directly it must come within 1.5 m. A pond marker only points to a pool. The sea, springs and water promised to the soil or evaporation cannot supply a serving. Even a 1 mL claim prevents a draw from the last litre.

A carried litre stays in the water balance. On a [garden bed](/plants#sowing-a-garden), water enters the root zone and any excess stays on the surface. Drinking or cooking with raw water removes it from the balance once. Drinking the resulting juice has no second water cost.

On the [workshop trip](/lab#replay-the-workshop), the creature took **36 litres** from the pond. Three watered the crops, 25 saturated a raised bed for mud and eight went into the [recipes](/recipes) for juice, mortar, wet clay and bread.

## A channel moves water

<Clip src="/media/irrigation-channel.mp4" poster="/media/irrigation-channel.jpg" alt="The gardener digs one block from a bank; water runs down the channel to a carrot bed.">

The gardener removes one block from the bank (`-case irrigation -arm treatment`). On the next liquid step, water from the header pool runs down the channel and reaches the carrot. [Compare the plant with and without the channel](/lab#one-dig-two-outcomes).

</Clip>

## Water over a lip

A pool only spills once its surface stands above its lowest edge by the material’s spill height: 125 mm for water on the island, 375 mm in the lab worlds. Below that, the water stays and can soak into the ground or evaporate. A **land sheet**, a pool one layer deep on ground that was dry at the opening, has no spill height: it pours everything above its edge, so rain never stands on a terrace for long. Where water keeps pouring over an edge, Go records a fall and the viewer draws it.

<Clip src="/media/falls.mp4" poster="/media/falls.jpg" alt="Water pours from the lake over a stone lip into the river below.">

The lake’s outlet falls into the river, drawn from a recorded stream (`breach-the-lake`) on the island before its redesign.

</Clip>

### Step through a breach

A scripted dig opens one cell under the lake’s edge. Step through the events Go recorded: the creature gets dirt, water enters the opening, and the lake level changes. Several events can share a tick.

<BreachReplay />

The cross-section is a sketch of the edited column. Tick, sequence, cell material and lake levels come from the recorded stream. To run the full script yourself, start the runtime with `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json` and an empty store.

## A year of water on the island

Since its [redesign](/source/docs/adr/0023-island-redesign.md.txt) the island has four seasons. Every slope steps down to a channel or the sea, and no pool or column is trapped. Over three years on five climates, flooding never covered more than 2 of 157,512 counted beds at any sample, and no bed stayed flooded for two days. The water stocks of year 3 stayed within 10% of year 2's. The ground does dry in summer: on the upper bed of a terrace step, the water table falls out of reach, and 15–19% of open bed-days in each climate's driest region read dry at noon. The [review record](/source/docs/reviews/2026-12-18-island-redesign.md.txt) has every figure.

## One wet season, before the redesign

The old island’s year had a dry half and a wet half. In the wet half, the ground filled, the water table rose and low, flat ground started to flood. The charts and pictures come from a full simulated year on that island.

<FloodYear />

<Clip wide src="/media/island-year.mp4" poster="/media/island-year.jpg" alt="The island seen from above, one frame per day at noon from day 2 to day 59. In the wet half, water spreads over the low ground.">

The installed island at noon on each day of its first year, recorded in World Lab (`-case island`) on 14 December 2026. Watch the low ground in the wet half.

</Clip>

<div class="pair">
  <figure><img :src="withBase('/media/flats-dry.jpg')" alt="The central flats with the homestead, paths and a small pond on a dry day." loading="lazy" /><figcaption>The central flats on day 10, in the dry half.</figcaption></figure>
  <figure><img :src="withBase('/media/flats-wet.jpg')" alt="The same view on day 58. Standing water covers the flats around the homestead." loading="lazy" /><figcaption>Day 58, late in the wet half. Same camera.</figcaption></figure>
</div>

## Why the old flats stayed wet

On the old island three things kept the flats flooded:

1. **A pool kept water below its spill height.** That was enough to flood roots on a flat shelf.
2. **Full ground could not drain.** When the water table reached the bed, soil had nowhere to send water.
3. **Plants drank little.** Most wet-season water left the island through its edges, not through roots.

Digging a channel moved flooding downhill rather than removing it. The [water balance, shallow pool and routing studies](/roadmap#plans-and-evidence) give the measurements.

The redesign answered each one. Land sheets pour with no spill height. Groundwater drains sideways into channels, lakes and the sea where they cut below a bed (**baseflow**). Leafy plants draw extra water with warmth and light (**transpiration**), though never below what the plants rooted there need. Runoff that gathers at the foot of a terrace step now drains on, instead of standing as a pool. Of these, the land sheets and the runoff fix ended the flooding; baseflow and transpiration together take only a few percent of the rain.

## Snow and ice

On the island and in the [seasons lab](/weather#four-seasons), winter brings snow, frozen ground and ice.

- **Snow lies where it falls.** Each bed keeps its own snowpack, counted in millilitres of water. Snow never soaks in, runs off or evaporates. Snow on a pond joins the pond. Snow on the sea or a spring is not stored, as with rain.
- **Snow melts above 0 °C.** It melts faster on warmer and sunnier days. Meltwater becomes surface water on that bed and follows the usual soil and runoff rules.
- **Frozen ground takes in no water.** Soil at or below 0 °C is frozen, so spring meltwater runs off instead of soaking in. A deep enough snowpack keeps the soil beneath it at 0 °C.
- **Ponds freeze whole.** After half a day at −1 °C or colder, a pond freezes, and after half a day above 1 °C it thaws. It stops evaporating, and the rain and snow that land on it wait until it thaws, showing as snow on the ice. Water keeps flowing in and out beneath the ice, and the creature can walk across it.
- **Digging keeps every litre.** Digging or building over a snowy bed turns its snow into surface water on the spot, so none is lost.

The viewer gets snow cover for each 2 m patch as none, dusting or deep. A creature sees snow on the ground it can see, and ice on the water.

In the seasons lab, over three years on each of five climates, snow covered at least 90% of open land on every winter day, and was gone by spring day 7. Ponds stayed frozen for 13–14 of the 15 winter days and were open by spring day 5. The water balance closed at all 25,921 checks of each run. The [release review](/source/docs/reviews/2026-12-17-four-seasons.md.txt) has every figure.

## How runoff finds its way

Runoff searches downhill, bed by bed, for the lowest surface it can reach. On a wide flat the search can be long, so Go caps the work per liquid step and resumes where it stopped. The search state is part of the save, so a restart continues the same search. [Architecture](/architecture#keeping-water-fast) explains how the work is capped.

<!-- sources:internal/world/rain.go internal/world/soil.go internal/world/waterbudget.go internal/world/snow.go internal/world/ice.go contracts/v1/fixtures/streams/breach-the-lake.jsonl docs/reviews/2026-12-13-shallow.md docs/reviews/2026-12-13-water.md docs/adr/0022-four-seasons.md docs/adr/0023-island-redesign.md docs/reviews/2026-12-18-island-redesign.md -->
