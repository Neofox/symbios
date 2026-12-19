# W2.1 · Four seasons — design

**Status · 17 December 2026 · draft for Jérôme's review, after a builder check.** This phase is the
cold-weather task that [W2](../plans/2026-12-10-world-first.md#w2--celestial-clock-seasons-climate-weather)
deferred ("snow, ice and phase changes await a cold-weather task"). It comes
before the island redesign and W7.

## Intent

Jérôme wants four real seasons: a dry, hot summer, a wet autumn, a cold and
snowy winter, and a spring that brings everything back. The island's ecology
should then follow the year on its own. Some plants die in winter, spring
restores them, and the ground drains and dries naturally instead of staying
saturated.

This phase builds that climate and the winter physics it needs, and proves
them in the World Lab. The [island redesign](#after-w21-the-island-redesign)
then installs the climate on a reshaped island.

## Where the world stands

- **Two seasons, barely different.** The year is 60 days. Weather v1 aims at
  `T = 13.0 °C + 36.0 °C × S + 7.5 °C × daylight` and
  `H = 690‰ − 180‰ × S − 100‰ × daylight`
  ([`weatherTargets`](../../../internal/world/weather.go)). S is the sun's
  seasonal term ([`CelestialAt`](../../../internal/world/celestial.go)), and at
  latitude 40° with a 25° tilt it stays within ±0.272.
  - Winter targets are 3.3 °C at night and about 6.4 °C at noon.
  - Summer targets are 22.7 °C at night and about 29.9 °C at noon.
  - Nothing ever freezes.
- **The summer is a net wet season.** On the island in years 2 and 3, each
  30-day warm half admits 193–237 mm of rain. Soil evaporation removes
  47–50 mm, open water 30–33 mm, and plants about 2 mm. The cold half gets
  850–935 mm. The root zone stays above 900‰ for most of the summer on open
  ground, and groundwater creeps up every year
  ([water spike, 17 December](#evidence)).
- **No snow, ice, frost, dormancy or leaf drop** exists anywhere in the code,
  contracts or assets.
- **Every tree dies in frost.** Tree stages tolerate 0–34 °C. Below their
  minimum, condition falls 120‰ an hour ([`limit` and `respond`](../../../internal/world/roots.go)).
  Annuals and the mushroom (12–32 °C) already die each winter and return from
  seed and spores.
- **The calendar already fits four seasons.** The sun's declination is
  `tilt × sin(2π × yearFraction)`, so day 0 is the spring equinox, day 15 the
  summer solstice, day 30 the autumn equinox and day 45 the winter solstice.

## Goals

1. Four seasons that emerge from one climate on the 60-day year, each 15 days:
   spring on days 0–14, summer 15–29, autumn 30–44 and winter 45–59.
2. Snow that builds up while it is freezing and melts into the soil and the
   streams.
3. Frozen ground, ice on still water, winter dormancy for perennials, and leaf
   drop for deciduous trees.
4. A mushroom whose growth does not depend on light, and every species able to
   come back each spring.
5. A World Lab case and an independent climate check that show all of it
   over three years on five climates.
6. Viewer support for snow, ice, bare trees and snowfall.

## Non-goals

- **No change to the installed island's behaviour.** It keeps today's climate
  values until the island redesign (Jérôme chose approach B).
- **No new species or fauna**, and no island terrain. Only the lab layout is
  new.
- **No creature effects** such as cold, slipping or walking speed in snow.
  Those belong to the mind phase.
- **No leaf litter.** Leaf drop changes shade and looks, not plant mass or soil
  nutrients. *(Claude's call)*
- **No change to the year length, the latitude or the tilt.**
- **No hail, sleet, blizzards or wind-blown snow.**

## Anti-goals

These would technically pass, but defeat the purpose:

- Seasons as four hard-coded themes. The world-first plan's
  [decision 6.2](../plans/2026-12-10-world-first.md#62-season-length-and-how-many-seasons)
  stands: seasons emerge from the climate, and plants respond to temperature,
  light and moisture, never to a season name.
- A snowpack or ice that creates or destroys water. Every litre of snow and ice
  stays in the water budget.
- Tuning the climate check against the held-out climate.
- A summer so hot that heat kills the plants it was meant to help. Soil at
  noon runs up to 8 °C above the air
  ([`soil.go`](../../../internal/world/soil.go)), and species tolerate 32–36 °C.

## Approaches

- **A. Install on the island at the end of the phase.** You would see seasons on
  today's island sooner, but that island was not built for frost or a dry
  summer, so it would look broken until the redesign. The W6 trip would be
  re-recorded twice.
- **B. Prove it in the World Lab; the island switches in the redesign
  (chosen).** The island goes from one working state to the next, and the W6
  trip is re-scouted only once.
- **C. Two phases, water then life.** Smaller reviews, but frost kills every
  tree until the second phase lands, and the plant rules change twice.

## Decided by Jérôme (17 December 2026)

- Four real seasons: dry and hot summer, wet autumn, cold and snowy winter,
  plus spring.
- Climate first, then the island redesign.
- Keep the 60-day year, so each season lasts 15 days.
- Snow is a snowpack that melts, shown in the viewer.
- Also build frozen ponds and lakes, bare deciduous trees and frozen ground.
- Approach B.
- "Fungi need no light" for the mushroom. This was decided for the island and
  lands in this phase so the plant rules change once *(Claude's call)*.

## The climate

**Targets come from the island's data, not the code.** Weather law 2 aims each
region's temperature and humidity at a smooth yearly curve plus the same
daylight terms as today. The curve's values live in the manifest's `climate`
section, and the weather keeps its gusts, regions, cadence and persisted RNG.
The curve must allow the temperature to lag the sun, and humidity to peak in
autumn while it dips in summer. A mean plus two yearly harmonics is enough.
The exact form is left to the builder.

**The installed island keeps today's weather exactly.** Its values make law 2
reproduce law 1 to the bit. The test is a one-year `worldlab weather` CSV of
the installed island, which must match main's byte for byte. Under those values
nothing freezes, so snow, ice, frozen ground, dormancy and leaf drop never
trigger on today's island.

**The four-season values live in a new lab manifest**, `worlds/seasonlab`. It
is a copy of the field-lab manifest with the four-season climate and the new
species traits. `worlds/fieldlab` keeps today's weather as the W4 control
*(Claude's call)*.

**Season targets.** These are regional daily means, proposed for Jérôme's
approval. They are tuned in the lab before they are frozen.

| Season | Days | Air temperature | Share of the year's precipitation | What happens |
| - | - | - | - | - |
| Spring | 0–14 | rising from about 4 to 16 °C | 20–25% | Snow melts in the first days, and the ground thaws. Annuals sprout once the soil reaches 12 °C. |
| Summer | 15–29 | mean 22–26 °C, afternoons 28–32 °C | at most 12% | Hot and dry. The root zone dries into the middle range on open ground. |
| Autumn | 30–44 | falling from about 16 to 4 °C | at least 40%, the wettest | Mushrooms fruit, and deciduous trees drop their leaves. |
| Winter | 45–59 | mean −6 to −1 °C, below 0 °C on at least 10 days | 20–30%, mostly as snow | Snow lies, still water freezes, and perennials sleep. |

The annual total stays within 800–1,200 mm of water equivalent over open land.
Today's island gets about 1,100–1,170 mm.

> **Correction, 17 December 2026.** The island figure above is wrong on the
> measure the gate uses. `worldlab climate` reads 1,640–2,140 mm per region on
> seed 20261207. The seasons lab is deliberately drier. See
> [ADR 0022](../../adr/0022-four-seasons.md#execution-rulings).

**Seasonal condition.** The environment's `seasonalCondition` (cool_dry,
cool_wet, warm_dry, warm_wet) stays as it is, derived from the weather's
memory. A `freezing` value is added for when the temperature memory is below
0 °C *(Claude's call)*.

## Snow

- **Form.** Precipitation in a region whose air temperature is at or below
  0 °C falls as snow. The rain law admits it once, as today, but on land it
  goes into a snowpack instead of surface film.
  - Snow on a finite pool joins the pool, or its ice (see Ice).
  - Snow on the sea or a spring stays excluded, as rain is today.
- **Snowpack.** Each supporting bed keeps a snowpack, counted in millilitres of
  water. Snow neither soaks in nor runs off.
  - `fieldPatch.Evaporation`, one value per bed coded as runs, is the model to
    follow ([`fieldstate.go`](../../../internal/world/fieldstate.go)).
- **Melt.** Above 0 °C, a bed's snow melts at a rate set in data, per degree
  above freezing plus a sunlight term. Meltwater becomes surface film on that
  bed, and the existing soil and runoff laws carry it on.
  - The degree-day rate, sunlight weight and thresholds are manifest values.
- **Insulation.** Under at least a set depth of snow, a zone's soil temperature
  relaxes toward 0 °C and goes no lower.
- **Ledger.** Snow is a water stock in `fieldLedger` and `WaterBudget`.
  `CheckFieldBalances` must still close on every sample, with snowfall, melt
  and snow stock as their own lines.
- **Edits.** Digging, placing, building on, or flooding a bed with snow on it
  keeps every litre. Where the snow goes is left to the builder, but no edit
  may lose or create water.

## Frozen ground

A zone is frozen while its soil temperature is at or below 0 °C. A frozen zone:

- takes in no water, so film from rain or melt stays on the surface and runs
  off by the existing routing;
- sends no water to the groundwater and loses none to evaporation;
- gives no water to roots (root activity is already 0 at or below 2 °C).

Groundwater, lateral flow and seeps continue below it. Thaw is immediate: once
the zone is above 0 °C, the soil law resumes. Spring meltwater on still-frozen
ground therefore runs off, which is what keeps no-trap terrain from flooding.

## Ice

- **Which bodies freeze.** Finite pools only, never the sea or a spring.
- **When.** A pool freezes after its region's air has stayed at or below a
  freezing threshold for a set time. It thaws after the air has stayed above a
  thaw threshold for a set time. Both thresholds and times are manifest values.
- **What ice does.** Ice is a state of the whole body, not a block material
  *(Claude's call, see Calls I made)*.
  - A frozen body loses no water to evaporation.
  - Precipitation on it lies as snow on the ice. The body keeps that stock and
    melts it into its water at the thaw.
  - **Water keeps flowing under the ice.** Spill, falls and merges continue as
    today. The 40 L/tick spring would otherwise pile about 260 million litres
    behind 15 days of ice.
  - The creature can stand and walk on a frozen body: navigation treats the
    body's top water cells as floor while it is frozen. Pages refresh at
    freeze and thaw.
- **Thaw with a creature on the ice.** The thaw waits until no creature is
  standing on that body. If that never happens, the builder picks a bounded,
  deterministic rule (such as moving the creature to the nearest shore support)
  and records it.
- **Freezing and thawing are events.** Each one is a body change in the
  existing `blocks_changed` stream (one `WaterBody` record), so viewers and
  replays see it.

## Plants in winter

New species traits go in `vegetation.schema.json`. Each one is explicit in
every manifest, with a value meaning "off" where the trait does not apply.

- **Dormancy (perennials).** A plant hardens and goes dormant ahead of the
  first frosts, triggered by shortening day length together with cooling. It
  wakes in spring once its soil zone has stayed warm for a set time.
  - A trigger on soil temperature alone misses early frosts. Noon soil runs up to
    8 °C above the air, while cold nights already reach the trees' 0 °C and the
    berries' and shrubs' 2 °C.
  - A dormant plant tolerates frost down to its species' frost limit, which is a
    new trait.
  - While dormant it does not grow, produce or seed, and it asks for no water
    or nutrients.
  - It takes no cold condition loss and builds no stress. Its fruiting timer is
    frozen.
  - Maintenance falls to a set fraction, which may be zero, so a perennial
    cannot starve through one 15-day winter.
  - Age keeps counting: a winter is part of a tree's life.
  - Annuals and the mushroom have no dormancy. They die in the cold and return
    from seed and spores, as today.
- **Leaf drop (deciduous species).** Oak, maple, birch, apple and the round
  tree drop their leaves when day length and air temperature fall below the
  species' thresholds, and leaf out again when both rise.
  - A leafless crown casts the species' bare-crown shade instead of its full
    shade, and pine stays evergreen.
  - Leaf state is per plant. It is checkpointed and reaches the viewer.
- **Light-independent mushroom.** A species flag takes light out of the
  mushroom's life entirely: out of its productivity, with no minimum and no
  maximum *(Claude's call)*.
  - It lives wherever moisture and temperature suit it, including the deep shade
    under two crowns, where tree seedlings (80‰ minimum) cannot grow.
  - Keeping a maximum would push it out from under deciduous trees in autumn,
    just when their bare crowns let the light through.
- **Species values in `seasonlab`.** A species value may change only when the
  four-season climate makes a recorded cause unavoidable *(Claude's call, the
  same rule as the homeostasis design)*. Each change records its cause, its
  evidence and why the new value is plausible. The island takes the same
  values in the redesign.
  - **Seed life to 90 days for flax, wheat, herb, carrot and the mushroom.**
    Seed that falls in summer must last until the spring soil reaches 12 °C,
    about 35–47 days later. Carrot's 22.5 days and the others' 45 cannot. The
    unmerged homeostasis branch made the same change for the old winter.
  - **The mushroom's temperature band may move** toward a cool-season fungus if
    the lab shows that autumn turns too cold, too fast, for its 12 °C minimum.
    It needs about five to six warm, moist days to fruit.
  - Berry and shrub seed (18.8 days) stays as it is, since the plants themselves
    survive the winter dormant.

## What the viewer and the creature see

- **Snow cover.** The viewer gets snow cover per 2 m patch in a few depth steps
  (none, dusting and deep, for example).
  - It arrives in the `/blocks` download and in a stream event whenever a
    patch changes step.
  - Ground under snow is drawn white, and snowfall particles replace rain
    particles when the region's air is at or below 0 °C.
- **Ice.** The water body record gets a frozen flag, and a frozen body is drawn
  with an ice look.
- **Bare trees.** `PublicPlant` gets its leaf state, and plant edits carry
  changes.
  - Broadleaf tree assets get a bare variant: a branch part that replaces the
    canopy.
  - Removing the canopy alone leaves holes, because `hideInside` deletes trunk
    voxels inside the crown ([`biomes.ts`](../../../assets/source/lib/biomes.ts)).
- **The creature** observes snow on its own cell and ice on water it can see,
  as local cues only. It never sees the climate curve.

## World Lab

- **`seasons` case.** A purpose-built layout, made by the
  [no-trap rules](#after-w21-the-island-redesign), under `worlds/seasonlab`. It
  has:
  - a mixed grove of deciduous trees and pine, with mushrooms beneath;
  - an open meadow with annuals, berries and shrubs;
  - a still pond with an outlet notch;
  - a spring-fed stream stepping down to the sea;
  - a bare slope.
  It runs three years with daily checkpoints, like `forest-island`.
- **`island-seasons` preview.** The installed island's terrain under the
  four-season values, in the lab only, for viewing. It is not gated: today's
  island is expected to struggle.
- **No-trap check.** A World Lab tool that finds every column without a path
  to the sea that never climbs, and every pool whose outlet is less than one
  layer below its banks. The `seasons` layout must pass it. `verify-seasons`
  uses it to define open, untrapped land, and the island redesign reuses it as
  its build check *(Claude's call)*.
- **`verify-seasons`.** An independent check that restores each daily
  checkpoint with the kernel and recomputes everything, as `verify-vegetation`
  does. It writes a CSV per criterion and a summary, and only a zero exit
  counts.

**The climate check.** These values are proposed for Jérôme's approval. The
`seasons` case runs on weather seeds 20261207, 20261208, 20261211, 20261219
and 20261220, three years each, judged per region over years 2 and 3.

| Criterion | Rule |
| - | - |
| Temperature | Season means inside the table above, with summer afternoons at 28–32 °C. Winter has at least 10 days below 0 °C. |
| Precipitation | Summer gets at most 12% of the year, and autumn is the wettest season with at least 40%. At least 80% of winter's precipitation falls as snow. |
| Snow | Snow covers at least 90% of open land on at least 10 winter days. Less than 5% of open land is still covered on spring day 7. |
| Ice | Still pools are frozen on at least 8 winter days and thawed by spring day 5. |
| Frozen ground | Open land is frozen on at least 8 winter days and thawed by spring day 7. |
| Summer drying | On open, untrapped land, the summer root zone sits in 200–900‰ on at least 60% of bed-days. Less than 5% falls below 200‰. |
| Water | The field and water budgets, snow and ice included, close on every sample. Year-3 water, snow and groundwater stocks are within ±10% of year 2. *Amended 19 Dec (island redesign, liquids law 10):* finite water compares the year means of the day-end stocks; see ADR 0022. |
| Plants | No perennial dies of cold, frost or starvation, awake or dormant. Every deciduous tree is bare at the end of autumn and leafed in mid-summer, and pine keeps its crown. Every annual returns from seed every spring. Mushrooms fruit every year. Heat losses are reported, not gated. |
| Repeat and restart | Two runs of a climate give identical hashes. A restart from a mid-winter checkpoint, with snow, ice and dormant plants present, reproduces the uninterrupted run. |

After the five climates pass, run once on the held-out weather seed 20261231
and report the result. Do not tune against it.

## Versions and contracts

- **Laws:** weather 1 → 2, rain 2 → 3 (snow), soil 4 → 5 (snowpack, melt,
  insulation, frozen ground), liquids 8 → 9 (ice), and vegetation 3 → 4
  (dormancy, leaf drop, light-independent species).
- **Checkpoint 18**, for the snowpack, ice and snow on ice, and plant dormancy
  and leaf state.
- **Protocol bump**, under the [change policy](../../../contracts/README.md):
  the manifest climate and species traits, the water body's frozen flag,
  `PublicPlant` leaf state, the snow-cover stream data, the `freezing`
  condition and the observation cues.
- **One ADR**, 0022, records the climate law, the winter physics, the lab
  manifest and the gate.
- **Start a fresh store.**

## Downstream

- **Island:** its manifest only gains the new fields with "off" values and
  today's climate values. Regenerate every island pin that depends on laws,
  the schedule or the checkpoint: the fingerprint, stream fixtures, contract
  fixtures and web pipeline tests.
- **Recordings:** re-record the W6 trip and the crops walk mechanically with the
  same commands. `verify-workshop` must pass all fourteen chains with the same
  results. A difference is a bug, because nothing on the island should behave
  differently.
- **Docs:**
  - the world-first plan, with W2.1 and its ledger;
  - the wiki roadmap, weather, water and plant pages;
  - `contracts/README.md` (schedule);
  - `AGENTS.md` (version line).

## Acceptance

- `verify-seasons` exits 0 on all five climates, and the held-out result is
  reported.
- The installed island's one-year weather CSV is identical to main's.
- `verify-workshop` passes all fourteen chains, and the crops walk passes.
- `make ci` with PostgreSQL required, `make race` and `make smoke` all pass.
- Jérôme watches a year of the `seasons` case in the private viewer and
  approves the seasons.

## Calls I made (for Jérôme to check)

1. **Ice is a whole-body state with water flowing beneath**, not a solid block.
   - Blocks would freeze outlet notches shut and need a new rule for water and
     the ledger.
   - The cost: the creature cannot dig or gather ice, and a lake freezes all at
     once rather than from its edges.
2. **No leaf litter.** Leaf drop changes shade and looks only.
3. **The mushroom ignores light completely**, with no maximum either. A
   maximum would push it out from under bare deciduous crowns in autumn.
4. **The fungi rule lands in this phase**, so the plant rules change only once.
5. **A new `seasonlab` manifest** carries the four-season climate, and
   `fieldlab` stays the W4 control.
6. **The climate check's numbers** in the two tables above are proposals.
7. **A `freezing` seasonal condition** is added.
8. **Species values may change in `seasonlab`** only with a recorded cause, and
   the island inherits them. The first change is seed life of 90 days for
   annuals and the mushroom.
9. **Dormancy hardens on shortening days and cooling, before the first frost.**
   A perennial dying of cold fails the check whether it is awake or dormant.
10. **The no-trap check is built in W2.1** and reused by the island redesign.

## Left to the builder

- The exact curve form and its fitted values, and the melt, freeze, thaw and
  dormancy parameters, within the targets above.
- How snow is kept through edits, the snow-cover depth steps, and how the
  stream event is chunked.
- The `seasons` layout's exact shape and its founders.
- The bare-tree asset parts.
- How `verify-seasons` samples checkpoints, and its file layout.

## After W2.1: the island redesign

The island homeostasis pass (branch `island-homeostasis`, not merged) failed
after six candidates. Its baseline review and the water spike below led
Jérôme to these decisions for the redesign that follows W2.1:

- **Same places, new shapes.** The home, oak, quarry, clay pit, lake, pond,
  river, fields, orchard and beehive meadow keep their cast and rough layout.
  Shapes, heights and exact positions move as drainage needs. The W6 trip,
  example scripts and fixtures are re-scouted and re-recorded.
- **No traps.** Every column has a path to the sea that never climbs, and every
  pool's outlet notch sits at least one layer (0.5 m) below its banks. A build
  check enforces both.
  - In the spike, one dug 0.5 m pit flooded a whole open plain for good.
  - On the island, every flat with a pit, a closed hollow or an overflowing body
    beside it flooded, and none without one did, except where water fell onto it
    from a flooded flat above.
- **The island's `spillHeadMm` drops from 375 to 125.** This is data. A pool
  spreads into a cell once it stands 125 mm (`minDepthMm`) above that cell's
  floor, but spills only what rises above lip plus spill head. At 375 or 250 it
  spreads across the flat before it spills. At 125 a dug pit leaves only a
  one-bed trickle to the sea.
- **The island installs the four-season climate**, the new species traits and
  the `seasonlab` species values.
- **The pass criteria** are proposed in the homeostasis review and still await
  Jérôme.

### Evidence

The throwaway water spike of 17 December ran small worlds beside a 375 mm sea
under the island's laws and weather, with no plants and no geology.

- Rain alone flooded no open landform with a downhill path to the sea, up to a
  92 × 48 m flat 1 m above the sea, over three years.
- A lake draining through a notch down seven channel steps to the sea, fed by
  a 40 L/tick spring, flooded no land at spill heads 375 or 125.
- Starting soil and groundwater at their after-winter fill (950‰) made year 1
  behave like year 2.
- Lowering summer humidity by 60‰ at midsummer halved summer rain. Flat grass
  then sat in 450–980‰ on 78–87% of summer bed-days, with no dry beds.

The harness, results and island attribution scripts are kept outside the
repository with the lab runs. They will be added as evidence with the island
redesign.
