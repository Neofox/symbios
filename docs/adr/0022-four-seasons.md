# ADR 0022 — Four seasons: climate law 2, winter physics and the seasons lab

Accepted on 17 December 2026, when Jérôme approved a year of seasons in
the private viewer and signed off the execution rulings made up to then.
The cleanup of 18 December, after his sign-off, added the rulings on the
dormant flood clock, snow on ice, cover lag, runoff into frozen pools,
held credits and ice footing
([review](../reviews/2026-12-17-four-seasons.md#8-cleanup-after-the-sign-off)).
Amends the
[post-W6 schedule](0021-post-w6-corrections.md#decision), the
[regional climate](0013-regional-weather-contract.md) and the
[format 2 fingerprint](0015-vegetation.md#format-2-fingerprint).
[Design](../superpowers/specs/2026-12-17-world-2-1-four-seasons-design.md) ·
[Plan and ledger](../superpowers/plans/2026-12-17-world-2-1-four-seasons.md#ledger) ·
[Release review](../reviews/2026-12-17-four-seasons.md)

## Context

The year has 60 days. Weather law 1 aimed every region at one formula
from the sun's seasonal term. Its two halves barely differed, the summer
was a net wet season and nothing ever froze. Below 0 °C every tree would
have died of cold.

Jérôme asked for four real seasons: a dry, hot summer, a wet autumn, a
cold and snowy winter, and a spring that brings everything back. He chose
approach B. The new climate is proven in World Lab first. The installed
island keeps today's weather until the island redesign installs the
climate on new terrain.

## Decision

### Climate law 2 (weather 2)

Each region aims its temperature and humidity at a curve taken from the
manifest's `climate.temperature` and `climate.humidity`:

```
target = mean + seasonal × S / 1000 + daylight × L / 1000
       + Σ over harmonics (sin × Ys_k / 1000 + cos × Yc_k / 1000)
```

- `S` is the sun's seasonal term and `L` the daylight term, as in law 1.
- `Ys_k` and `Yc_k` are `round(1000 sin 2πky)` and `round(1000 cos 2πky)`
  for the year fraction `y`. `CelestialAt` rounds them to permille before
  any law uses them.
- A curve has at most two harmonics, with `cycles` 1 or 2 and no repeat.
  Each term uses truncating integer division.
- Temperature is in tenths of a degree, with a mean of −40 to 50 °C.
  Humidity is in permille, with a mean of 0 to 1000. The bundle check
  rejects anything outside these limits, since the schema cannot express
  them.

Gusts, regions, cadence, the persisted random stream and the 10-field
weather record are unchanged.

- **Day length.** `CelestialSample` gains `DayLengthPermille`, the share of
  the day with the sun up. At 40° north and 25° tilt it runs from 372‰ to
  628‰. `DaysShortening` is true from the summer solstice (day 15) to the
  winter solstice (day 45).
- **Freezing.** The `seasonalCondition` gains `freezing`, used whenever the
  region's temperature memory is below 0 °C.

The island's curves are temperature `{mean 130, seasonal 360, daylight 75}`
and humidity `{mean 690, seasonal −180, daylight −100}`, with no
harmonics. They reproduce law 1 to the bit. Its one-year weather CSV equals
`main`'s byte for byte ([island evidence](../superpowers/evidence/2026-12-17-w2-1/island.md)).

The seasons lab uses temperature `{90, 0, 75, [{1, 106, −106}]}` and
humidity `{657, 0, −100, [{1, −30, 5}, {2, 35, 15}]}`. The harmonics lag
the temperature behind the sun and make autumn the wettest season.

### One switch for winter

All winter physics sits behind `climate.winter.enabled`. The island and
`fieldlab` set it false, so every rule below is inert there. The
installed island also turns every species trait off. Its weather never
goes below 0 °C, and the switch keeps it unchanged even if it ever did.

| Winter value | Default (Task 1) | Seasons lab | Why it moved |
| --- | --- | --- | --- |
| `snowAtOrBelowDeciC` | 0 | 0 | |
| `meltMmPerDegreeDay` | 4 | 8 | At 4 and 6 the snow lay until spring day 9–13 |
| `meltMmPerSunDay` | 6 | 10 | With 8 and 10 open land is under 5% snow by spring day 6–7 |
| `insulationMm` | 20 | 20 | |
| `coverDustingMm`, `coverDeepMm` | 2, 20 | 2, 20 | |
| `iceFreezeAtOrBelowDeciC` | −20 | −10 | The default froze the pond on as few as 6 winter days |
| `iceFreezeAfterMs` | 43,200,000 | 21,600,000 | With −1 °C for 6 hours, pools freeze on 13–14 winter days |
| `iceThawAboveDeciC`, `iceThawAfterMs` | 10, 21,600,000 | 10, 21,600,000 | |

When winter is enabled, the bundle check also requires `coverDeepMm` ≥
`coverDustingMm`, `iceThawAboveDeciC` ≥ `iceFreezeAtOrBelowDeciC`, and a
volume origin on the 4-block patch grid.

### Snow (rain law 3)

Where a region's air is at or below `snowAtOrBelowDeciC`, the rain step
admits its whole millimetres as snow instead of rain.

- **On land** snow lies on the bed that rain would reach, as a per-bed
  snowpack counted in mL. It is applied lazily, as rain is. Snow never
  soaks in, runs off or evaporates.
- **On a finite pool** it joins the pool as rain does. If the pool is
  frozen, it waits with the pool's other held credits (see Ice).
- **On the sea or a spring** it is excluded, as rain is.

Snow is a water stock. The budget gains `admittedSnowMl`, `excludedSnowMl`,
`meltMl` and `snowMl`, and `CheckFieldBalances` still closes at every
sample.

- **Edits.** Before an edit rebuilds a patch, the snow on each affected bed
  becomes surface film on that bed, counted as melt. The existing film
  relocation then keeps every litre.
- **Rising water.** Snow on a bed that a rising pool covers joins the water.

### Melt, insulation and frozen ground (soil law 5)

- **Melt.** Only while the air is above 0 °C, a bed's snow melts at
  `meltMmPerDegreeDay × air / 10 + meltMmPerSunDay × light / 1000` mm per
  day. The remainder is carried exactly, and melt is capped at the stock.
  Meltwater becomes surface film, and the existing soil and runoff laws
  carry it on.
- **Insulation.** While a zone's mean snow is at least `insulationMm`, its
  soil temperature relaxes toward 0 °C and goes no lower.
- **Frozen ground.** A zone is frozen while winter is enabled and its soil
  is at or below 0 °C. A frozen zone:
  - takes in no water: no absorption, no capillary rise, and no water from
    a pool;
  - sends nothing to the groundwater;
  - loses nothing to soil evaporation.

  Irrigation onto it stays as film on that bed. Lateral groundwater flow and
  seeps continue below it. The thaw is immediate.
- **Snow cover.** A bed with at least `coverDustingMm` of snow has no film
  or soil evaporation.

### Snow cover in the block world

Cover is published per 2 m patch of 4 × 4 columns. A patch is level 2 when
the mean snow over its top beds is at least `coverDeepMm`, and level 1 when
it is at least `coverDustingMm`. The ice of a frozen pool counts as a top
bed. Its snow is everything the pool holds in transit (below), shared
evenly over its top cells that no solid covers.

- **Download.** `/blocks` lists `snow` (levels 1 and 2), sorted by z then x,
  and omits the list when it is empty.
- **Events.** The soil step ends with `snow_cover_changed` for the patches
  that changed level (0 to 2), in z then x order, at most 4,096 per event.
  A dig that takes the last support of a patch with cover also sends
  level 0 for that patch, in its own step after its `blocks_changed`
  (actions law 8). The world fingerprint hashes the cover, so the runtime
  stamps each such seq as the block summary's revision, as it does a
  `blocks_changed` seq.
  No chunk revision moves. This extends ADR 0012's revision rule. A summary
  (E, R, F) must hold F at every cursor in [R, E], and a snow event between
  R and E would break that.
- **Observation.** A creature sees `snowCover` (`dusting` or `deep`) on the
  exposed top bed of a patch, and `frozen` on visible water. It never sees
  the climate curve.

### Ice (liquids law 9)

Only finite pools of the field water freeze, never the sea or a spring.
Ice is a state of the whole body, not a block material.

- **Freeze and thaw.** Once per liquid step, each pool reads its anchor
  region's air:
  - `ColdMs` grows while the air is at or below `iceFreezeAtOrBelowDeciC`
    and otherwise resets, and the pool freezes when it reaches
    `iceFreezeAfterMs`;
  - `WarmMs` grows while the air is above `iceThawAboveDeciC` and
    otherwise resets, and the pool thaws when it reaches `iceThawAfterMs`.
- **A frozen pool.** It does not evaporate. Rain and snow on it are held as
  undelivered credits until the thaw. Spill, falls, merges and the flow
  beneath the ice continue as before. A merge keeps the surviving body's ice
  state, and split parts inherit it.
- **Held credits arrive one water step after the thaw.** Freeze and thaw
  run after the step's pass and its flow event. Delivering the credits in
  the thaw step would need a second pass and a second flow event in one
  step, so they arrive 500 ms later, with the next step's flow.
- **Events.** Each liquid step in which pools froze or thawed sends one
  `blocks_changed` with cause `ice` after its flow event. It has no cells
  and no chunks, only the full record of each changed pool, with
  `frozen: true` when frozen and no flag when thawed.
- **Walking on ice (actions law 8).** The top water layer of a frozen pool
  is floor for navigation, and the pages refresh at every freeze and thaw.
  Feet never stand inside ice: a creature wading in a pool that freezes is
  lifted onto the ice above it.
- **A creature on thawing ice.** The thaw waits while a creature stands on
  that pool. After a full day of waiting (432,000 ticks), the creature moves
  to the nearest standable cell that is not ice, by Manhattan distance and
  then y, z and x, and the pool thaws. A cell at or above the ice's layer
  wins over any cell below it, so a cave under the pond never beats its
  shore. With no such cell anywhere the pool stays frozen under the creature
  and the search waits another day. If the ice drops a layer under a
  creature it moves at once: to the nearest cell off the ice at or above the
  old layer, else onto the lowered ice, else to a cell below. A wader whose
  pool freezes moves to the cell above its feet, or the same way if it
  cannot stand there. These moves write only the creature's position, with
  no event, and viewers see them as a pose change.

### Plants in winter (vegetation law 4)

Every species profile now states these traits. Zeros and `false` mean off.
A bundle without winter refuses every trait but `lightIndependent`, so a
winterless save never holds a dormant or bare plant. The bundle also
refuses dormancy on an annual, a frost limit at or above the wake
temperature, `deciduous` without dormancy and `bareShadePermille` without
`deciduous`.

| Trait | Meaning | Seasons lab |
| --- | --- | --- |
| `dormancy.enterDayLengthPermille` | Day length at or below which a plant may harden | 450 for trees, berry and shrub; 0 for annuals and the mushroom |
| `dormancy.enterAtOrBelowDeciC` | Air memory at or below which it does | 10 °C |
| `dormancy.wakeAtOrAboveDeciC`, `wakeAfterMs` | Soil warmth that wakes it, and for how long | 5 °C for 12 hours |
| `dormancy.frostLimitDeciC` | The coldest soil a dormant plant takes without harm | −30 °C for trees, −25 °C for berry and shrub |
| `dormancy.maintenancePermille` | Share of normal maintenance paid while dormant | 0 |
| `deciduous`, `bareShadePermille` | Bare while dormant, and the shade a bare crown casts | oak, maple, birch, apple, round and plum, 150‰ |
| `lightIndependent` | Light plays no part in its life | the mushroom |

- **Entering dormancy.** A plant enters when the day length is at or below
  its threshold and its region's air memory is at or below its temperature.
  Entry uses short days, not shortening ones, so a tree that a late-winter
  thaw wakes hardens again on the next cold day.
- **Waking.** It wakes on lengthening days, after its soil has stayed at or
  above the wake temperature for the wake time without a break.
- **While dormant:**
  - it does not grow, produce, fruit or release seed;
  - it asks for no water or nutrients;
  - its condition and stress do not change unless the soil is colder than
    its frost limit, which applies the existing cold response;
  - it pays `maintenancePermille` of its maintenance;
  - its age keeps counting.

  A dormant plant still withers if it loses its support. Its flood clock is
  paused while it is dormant, neither run nor reset, so a plant that wakes
  under water has its flood grace left and is not killed at once by the
  time it slept.
- **Leaf drop.** A plant is bare exactly while it is dormant and deciduous.
  So leaf drop and leaf-out are one state machine. A bare crown casts
  `min(stage shade, bareShadePermille)`. `PublicPlant.bare` reaches the
  viewer through the existing plant edits. Pine stays green.
- **The light-independent mushroom.** Its root activity takes full light at
  all times, and light leaves its bed test and its stress limit. It has no
  light minimum and no maximum.
- **Frozen seed does not germinate.** This rule was added during execution.
  A seed lot whose zone is frozen banks no suitable time and cannot sprout,
  even with its time already banked. A trace on seed 20261207 found two pines
  and a maple sprouting on winter day 5. The soil was at 0 °C, frozen, under
  68 mm of snow, and the tree seeds' minimum is 0 °C. Frozen ground takes in
  no water, so a seed there cannot take any up. The rule is inert where
  winter is disabled.

Annuals and the mushroom have no dormancy. They die in the cold and return
from seed and spores, as the design says.

**Seed life of 90 days.** `viabilityMs` was 22.5 days for carrot and 45 days
for wheat, flax, herb and the mushroom. In the seasons lab it is
3,888,000,000 ms (90 days) for all five. All five die every winter, so next
year's plants come only from seed shed before it. The annuals shed on days
20–40, and the year-2 plants appear on days 66–76. A carrot lot from day 40
would expire on day 62.5, before the earliest germination. A 45-day lot shed
on days 20–30 would expire inside the germination window. Ninety days covers
every lot shed in summer or autumn through the next spring. No other species
value changed. The mushroom's temperature band did not need to move: it
fruits on 16–26 days of every year.

### The seasons lab

`worlds/seasonlab` copies the `fieldlab` manifest and changes:

- its world ID and name;
- the volume, 64 × 32 × 48 blocks at origin (−16, −2, −12) m, which is on
  the patch grid;
- `startTimeOfDay` 0, so checkpoints and day counts fall at midnight;
- `founders: []`, because the layout plants its own;
- the climate curves, winter values, species traits and seed life above.

`fieldlab` keeps today's weather as the W4 control.

The `seasons` layout (`cmd/worldlab/seasons.go`) falls east in terraces,
from height 9 down to 5, to a sea strip. `worldlab traps` finds no trapped
column and no trapped pool in it.

- **Northwest:** a grove of oak, maple, birch, apple, round, plum and two
  pines, with six mushroom lots under the crowns.
- **Northeast:** a meadow of berries and shrubs.
- **Southwest:** a spring at the head of a stream groove that steps down to
  the sea, and a steeper bare slope.
- **Southeast:** a 4 × 4 pond whose notch, one layer below its banks, spills
  into the groove.

**The annual plots sit on the slope's top step, on peat.** Each annual has
its own plot of four three-seed lots, two blocks apart, at x 0 and 2 and
z 28–45, the far corner from the meadow. The peat covers x 0–3 from z 28 to
the south edge. This came from a diagnosis of why the
annuals did not return:

- The terrace flats and the slope's lower steps hold their root zones above
  900‰ until about spring day 14. Groundwater fills a patch from its upslope
  neighbours and drains it only toward lower ones, at a capped rate.
- Once the flats dried, the berries and shrubs had spread over the meadow.
  Their stems blocked the annual sprouts' 2 × 2 boxes.
- The top step has no upslope neighbour. It drains by spring day 6.
- On grass it was also the southwest's driest summer ground, and the plots'
  uptake pushed summer drying there over 5%. Peat holds 160 mm where grass
  holds 100 and drains at 2 mm/h instead of 8, so summer drying stays under
  3%.

A start state nearer equilibrium, with soil and groundwater at 900‰, was
tried first. It made the spring flats wetter and could not move stems, so it
was not adopted. No species value changed for the annuals.

**`island-seasons`** runs the installed island's terrain under the seasons
lab's climate and species values, in the lab only. It is a preview for the
island redesign and is not gated.

**Tools:**

- `worldlab climate` steps the kernel on a 16 × 16 plot of a manifest and
  writes each region's season table.
- `worldlab traps` checks a world's columns and pool outlets.
- `worldlab season-probe` writes daily snow, frost, ice, plant and seed-lot
  counts.
- `worldlab verify-seasons` is the gate.

### The gate

`worldlab verify-seasons -out DIR [-repeat DIR2]` reads only the recording's
report and checkpoints, the manifest and the kernel. It never reads the
run's own CSVs.

- It replays every recorded day from its midnight checkpoint, in parallel,
  and requires each day to end on the next checkpoint's tick, cursor and
  hash.
- It samples the weather every 3,000 ticks, and the fields, pools and plants
  at each soil step.
- It writes one CSV per criterion and a `summary.json`, and exits nonzero
  naming each failed criterion.

**Open land** is the day-0 column tops that `worldlab traps` finds
untrapped and that are not under a body. The seasons are days 0–14, 15–29,
30–44 and 45–59 of each year.

Years 2 and 3 (days 60–179) are judged per region. Year 1 starts from dry
soil and empty groundwater and is reported only. The exception is losses
and the evergreen check, which are judged in every year.

| Criterion | What `verify-seasons` requires |
| --- | --- |
| Temperature | Per region, years 2 and 3 pooled: spring and autumn means 4–16 °C, summer 22–26 °C, winter −6 to −1 °C. Summer afternoons (the highest sample from 12:00 to before 18:00) average 28–32 °C. Each winter has at least 10 days with a mean below 0 °C. |
| Precipitation | Per region, pooled: summer at most 12% of the year; autumn the largest season and at least 40%; snow at least 80% of winter's precipitation. |
| Snow | Per region and year: at 12:00 at least 90% of open beds hold `coverDustingMm` on at least 10 winter days, and under 5% do on spring day 7. |
| Ice | Per year: every pool present at 12:00 on at least 8 winter days, tracked by body ID, is frozen on at least 8 of them. Every pool present at 12:00 on spring day 5 is thawed. A winter with no judged pool fails. |
| Frozen ground | Per region and year: at 06:00 at least 80% of open zones are frozen on at least 8 winter days, and at most 20% are frozen at 12:00 on spring day 7. |
| Summer drying | Per region, pooled over summer days 15–29: the 12:00 root zone of open beds sits in 200–900‰ on at least 60% of bed-days and below 200‰ on under 5%. |
| Water | `CheckFieldBalances` holds at every soil step. Soil water and groundwater at the end of day 179 are within ±10% of the end of day 119. Finite water: the mean of year 3's day-end stocks is within ±10% of year 2's (amended 19 Dec, below). The snow stock is zero at the end of both summers (days 89 and 149). |
| Plants | In every year: no perennial dies of cold; none starves while dormant; no plant starves on a winter day; no perennial starves past the sprout stage; no evergreen is ever bare. In years 2 and 3: every live deciduous plant is bare at 12:00 on day 44 and leafed at 12:00 on day 22; every annual germinates on spring days 0–14; a mushroom fruits. |
| Repeat | Every day replays to the next checkpoint. With `-repeat`, every checkpoint of both recordings matches on tick, hash and cursor. |
| Restart | At least one winter day opens on a checkpoint with snow on open land, a frozen pool and a dormant plant, and replays to the next checkpoint. |

Reported, not gated:

- spring and winter precipitation shares, the ramp ends and the annual total;
- single years, and the snow at the end of winter;
- awake sprouts that starve outside winter, with their limit;
- annual and mushroom cold deaths, and heat deaths;
- the most leaf flips of one plant in a year.

The gate seeds are weather seeds 20261207, 20261208, 20261211, 20261219 and
20261220, each run for three years (180 days). Seed 20261231 is held out
and runs once at the end.

### Versions

| Item | W6 with post-W6 corrections | W2.1 |
| --- | --- | --- |
| Protocol | 9.0.0 | 9.1.0 (every change is an addition) |
| Block format | 2, fingerprint domain `symbios.w4` | 3, domain `symbios.w5` |
| Checkpoint | 17, 17 sections | 18, 17 sections |
| Weather, rain, soil, liquids, vegetation | 1, 2, 4, 8, 3 | 2, 3, 5, 9, 4 |
| Resources, workshop, actions | 1, 1, 7 | 1, 1, 8 |

The cadences and phases are unchanged: weather, soil and vegetation every
3,000 ticks, rain and liquids every 5, and resources, workshop and actions
every tick, at 100 ms per tick, all with phase zero, in that order.

**Format 3 fingerprint.** It follows the [format 2 layout](0015-vegetation.md#format-2-fingerprint),
with four changes:

1. The domain string is `symbios.w5`.
2. In the terrain digest each water body ends with one byte: 1 when frozen,
   0 otherwise.
3. Each plant ends with one byte after its products: 1 when bare, 0
   otherwise.
4. After the plant array comes the snow list: a count, then x and z (u32)
   and the level (one byte) of each patch.

**Checkpoint 18.**

- The fields section adds each region's cumulative snow depth, each patch's
  applied snow depth, cover level and per-bed snow with its melt remainder.
- The liquids section adds the field water's `ice` list: per pool, its
  cold, warm and deferral times and its frozen flag.
- The plant section adds each plant's dormant flag and warm time.

**Start a fresh store.** There is no migration. The island's bundle,
schedule, protocol, checkpoint and opening fingerprint changed, and nothing
else did.

## Execution rulings

These rulings, made while building, change what the design said or narrow
the gate. Each gives its cost if it is wrong.

- **The climate gate is the design's check table.** Spring 20–25%, winter
  20–30% and the "about 4 → 16 °C" and "16 → 4 °C" ramps appear only in the
  targets table, so they are reported. Over the 20 gate cells, spring is
  17.4–26.4% and winter 19.5–27.6%. The ramps run 2 → 20 °C and 19 → 1 °C,
  because a two-harmonic curve cannot narrow both. *Cost if wrong:* a
  third harmonic, which is a contract change, and a refit.
- **The annual total is reported.** The 800–1,200 mm target is outside the
  check table. `worldlab climate` measured 838–1,069 mm per region on the
  gate seeds. *Cost if wrong:* none today; it holds.
- **Years 2 and 3 are pooled** per region for the climate rows and summer
  drying, as the design says. Single years are reported. *Cost if wrong:*
  single southwest summers reach 5.8% below 200‰ (seed 20261207, year 2).
- **Starvation scope.** Gated: no perennial cold death at any stage (the
  kernel has no separate frost cause), no starvation while dormant, none on
  a winter day and none past the sprout stage. Reported: awake sprouts that starve outside winter, mostly
  under crowns that leaf out. The W4.1 baseline already lost 44–53 sprouts
  per run that way. *Cost if wrong:* it narrows a criterion Jérôme approved.
- **Annual and mushroom cold deaths are reported only.** The design says
  they die in the cold and return from seed and spores. *Cost if wrong:*
  none; their return is gated.
- **Annual return** means each annual germinates on spring days 0–14 of
  years 2 and 3, on every seed. *Cost if wrong:* a species that returns
  only from spring day 15 fails.
- **The snow stock is judged at the end of summer.** It must be zero at the
  end of days 89 and 149. The end-of-winter snowpack follows that winter's
  snowfall, with a year-3 to year-2 ratio of 0.88–1.26 across the seeds,
  which is weather, not drift. *Cost if wrong:* a snowpack that grows with
  snowfall is bounded only by the spring-day-7 cover check.
- **Finite water is still judged at the end of winter** (day 179 against
  day 119). There the pools are frozen and full, at 9,032,000 mL on every
  gate seed. *Cost if wrong:* a slow summer drawdown over two years would go
  unseen.
  *Amended 19 Dec (island redesign, decided by Jérôme):* under liquids
  law 10 the lab's land sheets drain to their lips, so the pools no longer
  stand full at the end of winter, and one day's stock swung by about 20%
  on two seeds while the year means barely moved. Finite water is now
  judged on year means: the mean of year 3's 60 day-end stocks within ±10%
  of year 2's. This also covers the summer drawdown above. Day 179 against
  day 119 is reported. See the island redesign spec and its calibration
  evidence (`docs/superpowers/evidence/2026-12-18-island/calibration.md`).
- **The island's precipitation figure was wrong.** The design said about
  1,100–1,170 mm. On the gate's measure, the climate tool's regional
  precipitation, the island gets 1,640–2,140 mm per region on seed 20261207.
  The seasons lab is deliberately drier. *Cost if wrong:* a higher humidity
  mean and a refit, which would make spring wetter.
- **A notch may be several columns wide.** An outlet is the 4-connected set
  of rim columns at the lowest rim top, and the bank is the lowest rim
  column outside it. *Cost if wrong:* a pool with a broad notch passes, but
  every bank column must still stand a layer higher.
- **Trap seeds are the sea's columns.** A world without a sea is an error,
  and a finite pool's own columns are judged by the pool rule only. *Cost if
  wrong:* a lab world without a sea cannot be checked.
- **The origin must be a multiple of 4 blocks** in a winter-enabled world.
  Otherwise snow publication would skip the world silently. The island's
  origin (−128 m) and `fieldlab`'s (−8 m) are aligned. *Cost if wrong:* none
  for installed worlds.
- **Dormant plants keep the unsupported response and pause the flood
  clock.** A dormant plant that loses its support withers. Its flood clock
  is paused while dormant, so it wakes with its flood grace left (cleanup
  2026-12-18; it first ran on). *Cost if wrong:* a plant flooded all winter
  takes its flood harm only after it wakes.
- **Sun melt needs air above 0 °C.** The plan's formula left the sunlight
  term ungated, but the design says melt happens above 0 °C. *Cost if
  wrong:* less winter melt on sunny days.
- **Frozen ground takes no water by any path.** Capillary rise is skipped,
  irrigation stays as film, and a pool's replayed withdrawal never settles
  into a frozen zone. *Cost if wrong:* frozen ground is slightly drier.
- **`bareShadePermille` is an absolute shade.** A bare crown casts the
  smaller of its stage shade and this value. *Cost if wrong:* small bare
  crowns cast slightly more shade.
- **`enterDayLengthPermille` is the share of the day with the sun up**
  (372–628‰ here). *Cost if wrong:* none in behaviour.
- **The frozen-seed rule is new kernel behaviour** (vegetation law 4,
  above). *Cost if wrong:* none on the island; lab seeds sprout a few days
  later.
- **The viewer stands a creature on ice and labels snow.** Foot placement
  treats a frozen pool's top water as solid, and the readings say "Snow" at
  air ≤ 0 °C. *Cost if wrong:* cosmetic.
- **Restart** passes on any winter day that opens with snow, a frozen pool
  and a dormant plant and replays exactly. Each gate seed has 38–39 such
  days. *Cost if wrong:* none; each of those days is a full restart.
- **Leaf state in year 1 is reported**, like the rest of year 1. It passes
  on every gate seed anyway. *Cost if wrong:* none.
- **`verify-vegetation` stops at its matrix stage** for `seasons`, which
  has one arm. `verify-seasons` is the W2.1 gate. *Cost if wrong:* none for
  the gate.
- **Snow on ice is all transit.** Rain, and runoff that meets the pool with
  no bed under it, read as snow cover until the thaw. *Cost if wrong:* a
  winter-rain pond shows snow.
- **Cover lags freeze and thaw.** A patch's published level follows the soil
  step, so it can trail a freeze or a thaw by up to one soil interval.
  *Cost if wrong:* a patch shows its old level for up to one interval.
- **Frozen pools keep two runoff paths.** The cleanup of 18 December held
  all runoff on a frozen pool until the thaw, then reverted it: the hold had
  no cap and flooded the seasons lab (see Open). Runoff offered from a bed
  beside a frozen pool enters at once, and runoff that meets the pool with
  no bed under it waits with the rain and snow. *Cost if wrong:* winter
  runoff raises a frozen pool under its ice, and the pool spills it as
  before.
- **Held credits arrive on the water step after the thaw.** Freeze and thaw
  run after the step's pass and flow event, so a pool's held rain, snow and
  runoff reach it 500 ms after its thaw, with the next step's flow. *Cost if
  wrong:* one water step of lag; delivering in the thaw step would need a
  second pass and a second flow event.
- **Ice footing.** Feet never stand inside ice. A move off ice prefers the
  nearest cell off the ice at or above the ice's layer, so a cave under a
  pond never beats its shore. A creature whose ice drops a layer takes the
  lowered ice before any cell below it. With nowhere off thawing ice, the
  pool stays frozen and the search waits a day. Each move writes only the
  position, with no event, because an event would need a contract change.
  *Cost if wrong:* a creature can be moved somewhere it cannot walk away
  from (Open).

Two test-only rulings change no behaviour. Go test manifests get the
island's winter values and law-1 curves. `TestClimateTableIsland` checks for
no frost, no snow and at least 70% of the precipitation in autumn and
winter, since the island's summer share is near 10%.

## Consequences

- `verify-seasons` exits zero on all five gate seeds, and a second
  recording of 20261207 matches it at all 181 checkpoints. The held-out
  seed 20261231, run once after the five, also passes all ten criteria.
  All six were recorded again at `e994245`, after the cleanup, with the
  same figures.
  Its numbers, the island preview and the CI runs are in the
  [release review](../reviews/2026-12-17-four-seasons.md).
- The installed island behaves as before. Only identities changed.
- Some margins are thin:
  - autumn is 40.8% of the year on seed 20261219, against at least 40%;
  - summer is 11.7% on 20261208 and on the held-out 20261231, against at
    most 12%;
  - the held-out seed's southwest root zone is in band on 70.7% of summer
    bed-days, against at least 60%;
  - snow cover and frozen ground clear on spring day 6–7, against day 7;
  - some annuals return in year 3 with only two germinations.
- Perennials creep toward the annual step. An apple sprout stood on it from
  day 163 of seed 20261220. Runs longer than three years may see the plots
  blocked again. This is a lesson in succession for the island redesign.
- Flat land holds spring meltwater for about two weeks. The redesign's
  no-trap terrain should step down.

## Alternatives

- **Ice as blocks.** Blocks would freeze outlet notches shut and need a new
  rule for water and the ledger. As a whole-body state, ice cannot be dug or
  gathered, and a lake freezes all at once rather than from its edges.
- **A separate leaf state.** Leaf-out and waking could then be tuned apart,
  at the cost of a second state machine.
- **A third harmonic** would narrow the spring and autumn ramps. It needs a
  contract change.
- **Changing annual species values,** such as their wettest root zone. The
  plots on the top step made it unnecessary.
- **Judging the end-of-winter snowpack within ±10%.** It measured how much
  snowfall varies from year to year (about ±25%), not drift.

## Open

- Runoff reaches a frozen pool two ways. Runoff that meets the pool where
  no bed supports it is held until the thaw, like rain and snow. Runoff
  offered from a bed beside it enters at once, and the pool spills it as
  before. Holding both (cleanup 2026-12-18) stored a whole winter of
  meltwater on the seasons lab's pool: 43 m³ in transit at the first thaw
  (day 62, seed 20261208), against 2.5 m³ of rain and snow without the
  hold. Within 45 simulated minutes of the thaw the lab held no
  finite water (9 m³ before), and later years found no still pool and no
  open bed in the northeast region: four seasons criteria failed. A hold
  needs a cap first, for example the pool's room below its lowest lip.
- The move off thawing ice prefers the shore's layer but does not check
  that the creature can walk anywhere from there.
- There is no hysteresis between waking and re-entering dormancy. At most
  two leaf flips per plant-year were seen.
- `verify-vegetation` has no `seasons` matrix rule.
- Creatures can still draw and drink water through ice until the mind
  phase. `drawLitre` (`internal/world/water_action.go:72`) has no frozen
  check. Water is still conserved. Refusing would need a reason code and a
  contract change.
- Creature cold effects, leaf litter, hail, sleet and wind-blown snow stay
  out of scope.
