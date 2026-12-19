# ADR 0023 — Island redesign: the four-season island and its water laws

Proposed on 19 December 2026. It waits for Jérôme to approve the look of a
year on the island, the gate and the merge. Nothing merges to `main` until
he does. Amends the
[W2.1 schedule](0022-four-seasons.md#versions) and
[W2.1's finite-water check](0022-four-seasons.md#execution-rulings), and
replaces the installed island of [ADR 0018](0018-pre-w6.md) and
[ADR 0020](0020-workshop.md).
[Design](../superpowers/specs/2026-12-17-island-redesign-design.md) ·
[Plan](../superpowers/plans/2026-12-17-island-redesign.md) ·
[Calibration](../superpowers/evidence/2026-12-18-island/calibration.md) ·
[Gate](../superpowers/evidence/2026-12-18-island/gate.md) ·
[Review record](../reviews/2026-12-18-island-redesign.md)

## Context

Jérôme asked to "redo the island with all we learned and make it a
pleasant habitat for all species, with variations so it's interesting to
look at, but also complete for the creature to explore and build on". He
had set two standards: every species survives each year, with winter
losses that spring always repairs, and the ground's shape and makeup
handle the water with very limited flooding.

The installed island failed both:

- Under its own climate, 6 of 13 species died out on all five test
  climates, and the oak on four.
- Under the four-season preview, every annual and the mushroom were gone
  by day 40.
- `worldlab traps` found 884 trapped columns and 6 trapped pools. The home
  meadow beside spawn flooded for good.

W2.1 ([ADR 0022](0022-four-seasons.md)) and six failed homeostasis
candidates showed why: water trapped where a pool's outlet is level with
its banks, waterlogged flats, annuals without open drained ground, and a
climate that kept the soil wet all summer.

The first full gate of the new terrain (candidate 1) then showed that
shape alone could not hold the water. Flooding grew year on year. In
year 2 on climate 20261208, of about 35,000 m³ of rain and snow, 77%
ran to the sea, 15% evaporated from soil, 0.4% went to plant uptake and
0.2% left as groundwater to the sea. Groundwater rose 4.6% a year. The
60-day year packs a year's rain into 60 days, about 15 mm a day, while
evaporation and uptake run at real daily rates of about 2.5 mm a day
([design, "Water balance"](../superpowers/specs/2026-12-17-island-redesign-design.md#water-balance-added-18-dec)).

## Decision

### The island

The island is new data. The terrain generator
(`assets/source/terrain/island.terrain.ts`, `island-sites.json`) was
rewritten without the old frozen 64 × 64 home-valley core. It was drafted
in a throwaway spike copy and imported, then corrected on the branch. The
volume (512 × 80 × 512 blocks of 0.5 m), the camera and the formats are
unchanged.

- **Same places, new shapes** (Jérôme). Home, the oak, the quarry, the
  clay pit, the lake, the pond, the river, the fields, the orchard and the
  beehive meadow keep their cast and rough layout. The places, heights and
  habitats are in the [design](../superpowers/specs/2026-12-17-island-redesign-design.md#the-island).
- **No traps** (Jérôme). Every land column reaches the sea without
  climbing, and every pool's outlet notch sits at least one layer below
  its other banks. `TestInstalledIslandHasNoTraps`
  (`cmd/worldlab/island_traps_test.go`) runs `worldlab traps` on the
  committed export and requires 0 trapped columns and 0 trapped pools.
- **Every slope drains.** No open bed lies more than about 6 m along its
  fall line from a step down. Annual and mushroom ground steps down 0.5 m
  about every 2 m. The building yard is the one deliberate flat, set at
  the highest ground of its footprint. The pipeline gains the surfaces
  `peat`, `loam` and `gravel`.
- **Climate.** The island installs the seasons lab's climate exactly
  (weather 2 curves, the quadrant layout) with winter switched on and the
  W2.1 winter values (Jérôme). The species carry the seasons lab's
  values and winter traits, including the light-independent mushroom
  from W2.1. `flora.plum` is species 14; the first 13 keep their order.
- **Water.** The island's `spillHeadMm` drops from 375 to 125, equal to
  `minDepthMm` (Jérôme). The soil profiles are the island's own, and the
  groundwater stays at 200 mm capacity, opening at 250‰.
- **The opening.** 1,363 props, 1,181 plants, 118 seed lots and 37 water
  bodies, among them `wb_pond`, `wb_lake` and the sea. Annuals start as
  mature or fruiting stands with seed lots, so the creature can gather
  wild seed on day 1.
- **Home.** Spawn stands on the pad at (0.5, 6.5, 2.5), on the drained
  yard beside the cabin. The kitchen garden is a peat knoll south-east of
  spawn. Its top step carries a **tilled bed**: three crown cells at world
  x 3..5, z 11 (blocks x 262..267, z 278..279, support y 26), surface only,
  for the W6 trip's sown flax and wheat.
- **Named bodies keep their names.** When a named site body and generated
  stream segments merge at export, the site name wins, so the pond is
  still `wb_pond`. A water marker must name a body of the export, or the
  world refuses to start (`TestNewStateRefusesWaterMarkerNamingMissingBody`).
- `contracts/v1/fixtures/valid/WorldManifest/island.json` stays
  byte-equal to `worlds/island/manifest.json`.

### Baseflow (soil law 6)

Decided by Jérôme on 18 December, after the first gate.

- A patch's groundwater discharges into a finite pool or the sea through
  a **seepage face**: a permeable bed of the patch that touches the body
  through a side face, where the body's level is below that bed's top.
  Incised channels, lake shores and the coast qualify.
- The rate is `baseflowRate` (4 mL an hour) per face per mm of head above
  the receiving level, capped at the water above that level. Each patch
  keeps one fractional allowance, shared by its receiving bodies. Law 5's
  coastal release is now the sea's case of the same rule.
- No baseflow reaches a spring, a frozen pool, a sea lying on a bed, or a
  body that **stands on land**: one with a cell that was air at the opening
  and rests on a solid cell. Baseflow never feeds a flood.
- The water joins the body at the contact. The budget gains
  `groundwaterToBodyMl` beside `groundwaterToSeaMl`.

### The runoff router (soil law 6)

Decided by Jérôme on 19 December, together with the land-sheet drain.

- When a runoff walk with an outlet finishes a column below its contour
  that holds film, the column keeps its film, offers no pool and is queued
  for its own walk. That walk drains it to its own outlet or, in a real
  hollow, offers the pool.
- Before this fix, such a column (the first bed below a terrace riser,
  full of the upper terrace's runoff) offered its film as a pool. The pool
  spread along the riser's foot as a sheet with no lip in reach.
  `TestRunoffRiserFootDrains` fails without the fix.
- No new state and no new version: soil law 6 began on this branch and
  has never been released.

### Transpiration (vegetation law 5)

Decided by Jérôme on 18 December.

- Each active plant draws `transpirationRate` (1,000 mL a day) per canopy
  cell beyond its growth demand. The canopy cells form the shading disc,
  dx² + dz² ≤ r². The draw scales with warmth (none at 0 °C, full at 25 °C,
  from the region's air) and the plant's effective light. The fraction
  carries per plant.
- A plant draws nothing while dormant (so a bare crown draws nothing),
  withered or unsupported, if its species is light-independent, or if its
  zone is frozen.
- The draw runs in its own pass of the soil step, after growth uptake and
  land evaporation. Per zone it shares only the water above the zone's
  **stop**: 400‰, raised to the highest moisture minimum of any plant
  rooted there (seed and growing stages, dormant or not) and of any seed
  lot on it. Unmet demand is forfeited. So a step in which transpiration
  drew ends at or above the stop, and the draw never makes a plant or a
  lot short at the next reading.
- Drought still compares uptake with growth demand only, so transpiration
  never causes stress.
- The water leaves the world as `transpirationMl`, beside `uptakeMl`.

### Land sheets (liquids law 10)

Decided by Jérôme on 18 December (option A).

- A **land sheet** is a finite body whose cells all lie in one layer,
  every one of them air at the opening. Its spill head is 0: it pours
  everything above its lowest counted lip's layer bottom.
- Every other body keeps its liquid's `spillHeadMm`: the sea, springs,
  installed pools and streams, pools deeper than one layer, a part split
  off an installed body, a refilled stream segment, and water in cells dug
  out of the ground.
- One opening-water or dug cell keeps the whole body at the full head.
- A frozen land sheet with a lip pours too: water flows on beneath ice
  (law 9).
- The class is derived from the cells and the opening on every use. No
  state, checkpoint field or contract shape changes. The manifest's
  `spillHeadMm ≥ minDepthMm` still holds for every other body.
- Why: a sheet one layer deep at the minimum depth has a spill level of
  its lip's layer bottom plus 125 mm, so with the spill head equal to the
  minimum depth it could never pour. Such sheets formed in the wet autumn
  and stood through about 20 frozen days, past the gate's 15-day limit.

Each change fails the gate's 15-day flood rule on its own: the land-sheet
drain leaves sheets on flats at riser feet (118–141 beds on three
climates), and the router fix alone leaves sheets held at a drop (82–141).
Together they leave none on all five gate climates
([calibration](../superpowers/evidence/2026-12-18-island/calibration.md#the-router-fix-without-law-10)).

### Fungi need no light

Nothing new here. W2.1 already made the mushroom light-independent
(vegetation law 4, `lightIndependent`). The island now installs that
trait with the seasons lab's species values.

### The W2.1 finite-water check

Decided by Jérôme on 19 December (option A). Under liquids law 10 the
seasons lab's land sheets drain to their lips, so its pools no longer
stand full at the end of each winter. One day's finite stock then swung by
about 20% on two seeds while the year means moved under 0.5%.
`verify-seasons` now judges finite water on year means: the mean of year
3's 60 day-end stocks within ±10% of year 2's. Day 179 against day 119
is reported as `finiteMlEndOfYear`. Soil water, groundwater and snow keep
their single-day checks. ADR 0022 carries the same amendment.

### The gate

`worldlab verify-island -out DIR [-repeat DIR2]` judges a 180-day
recording of `worldlab vegetation -case island -seed N`. Like
`verify-seasons`, it replays every day from its midnight checkpoint and
recomputes every criterion. The gate climates are 20261207, 20261208,
20261211, 20261219 and 20261220. 20261231 is held out and runs once.

The island's clock opens at 06:00, so day 0 is short. The midnight that
ends day d falls on tick d × 432,000 + 324,000. Days 59, 119 and 179 end
years 1–3. Years 2 and 3 are judged unless a row says otherwise.

| Item | What `verify-island` requires |
| --- | --- |
| 1 Build | 0 trapped columns and 0 trapped pools on the committed export. |
| 2 Climate | Per region, years 2 and 3 pooled: W2.1's temperature and precipitation rows. Snow, ice, frozen ground and summer drying are reported. |
| 3 Species | For all 14 species, living plants plus seeds in the ground above 0 at the opening and the end of every day. Every perennial species has living plants at the end of days 59, 119 and 179. |
| 4 Spring | Every annual and the mushroom germinates on spring days 0–14 of years 2 and 3. Every species has a fruiting plant in years 2 and 3. |
| 5 Winter | In all three years: no perennial cold death, no starvation while dormant, none on winter days 45–59. Annual and mushroom cold deaths are reported. |
| 6 Thriving | Each perennial's adults (young, mature, fruiting) at the end of day 179 are at least half those at the end of day 119, which must be above 0. Each spring's germinations of each annual and the mushroom lie at least 30 m apart. |
| 7 Flooding | Standing water of 125 mm or more, film included, covers at most 1% of counted ground at each of four instants a day, and no counted bed stays flooded for more than 60 samples (15 days) in a row. |
| 8 Stocks | Per region, year-mean groundwater and soil water of year 3 within ±10% of year 2. Island-wide soil nutrients at the end of day 179 within ±10% of day 119. The year-mean levels of `wb_pond`, `wb_lake` and `wb_sea` within ±50 mm. |
| 9 Repeat | Every day replays to the next checkpoint. With `-repeat`, every checkpoint of two recordings of one seed is equal. |

`verify-island` reports these nine items as eight criteria: build, climate,
species, spring, winter, flooding, stocks and repeat. Item 6 is checked
inside two of them, the adults under species and the 30 m spread under
spring.

**Counted ground** is every open column top at the opening that no body
covers. The stocks share each zone's water by capacity and each patch's
groundwater by column.

**Stop rule.** At most four full five-climate candidates, and never a
criterion loosened to pass. Candidate 1 (old laws) failed flooding and
stocks, among other items, on all five climates. Candidate 2 was stopped at 5% and is not a
complete recording. Candidate 2b (old laws) was recorded in full and its
checks were cut off by a session ending; Jérôme ruled on 19 December that
it counts. Candidate 3 is the third. One remains.

### Versions

| Item | W2.1 | W2.2 |
| --- | --- | --- |
| Protocol | 9.1.0 | 9.2.0 (two budget flows added) |
| Block format | 3, domain `symbios.w5` | 3, unchanged |
| Checkpoint | 18, 17 sections | 19, 17 sections |
| Weather, rain, soil, liquids, vegetation | 2, 3, 5, 9, 4 | 2, 3, **6**, **10**, **5** |
| Resources, workshop, actions | 1, 1, 8 | 1, 1, 8 |

The cadences and phases are unchanged: weather, soil and vegetation every
3,000 ticks, rain and liquids every 5, and resources, workshop and actions
every tick, at 100 ms per tick, all with phase zero, in that order.

**Protocol 9.2.0** adds `groundwaterToBodyMl` and `transpirationMl` to
`LabWaterBudget`.

**Checkpoint 19** adds the field ledger's cumulative baseflow into finite
pools (after `groundwaterToSeaMl`) and cumulative transpiration (after
`uptakeMl`). Each patch's coastal rate fraction becomes its baseflow
fraction. Each plant gains its last interval's transpiration and its
fractional transpiration carry.

**Checkpoint size.** The island has more soil than before. At tick 51,000
its checkpoint is 1,036,425 bytes raw and 124,648 stored, against
925,435 and 129,717 on the old island. ADR 0021's encoding tripwire at
that tick is re-pinned to 1,120,000 bytes raw; the stored ceiling stays
150,000 bytes. Stored size reaches 192,302 bytes at tick 420,000, where
nothing pins it.

**Start a fresh store.** The bundle, schedule, protocol and checkpoint
format all changed. There is no migration.

## Result

Candidate 3 (commit `82f0cff`) passes on all five gate climates
([gate](../superpowers/evidence/2026-12-18-island/gate.md)).
`verify-island` exits 0 on each, and a second recording of 20261207
matches all 181 checkpoints.

- **Thinnest gated margins.** Soil water per region, year 3 against year
  2: +9.0% in the northwest on 20261208, −7.8% and −7.5% in the southwest
  on 20261219 and 20261211, against ±10%. Berry adults keep 0.73 of their
  day-119 count on 20261208, against 0.5.
- **Wide margins.** At most 2 of 157,512 counted beds flood on any sample,
  and no run lasts two days. Nutrients move under 1%. Every spring's
  germinations spread at least 94 m.
- **Body levels do not move.** The pond and the lake sit at their spill
  levels at every midnight and the sea's level is fixed, so their year-mean
  levels change by 0 mm. The check guards against a body vanishing or
  losing its bank, not against drift.
- **Held-out climate.** 20261231 also passes 8 of 8. It ran once, after
  the five gate climates passed, from the same binary, and was never tuned
  against ([gate](../superpowers/evidence/2026-12-18-island/gate.md#held-out-climate-20261231)). Its thinnest margins are soil water −6.4% in the
  southeast and berry adults 0.87. Summer drying fails there as on the
  gate climates (6.1–14.6% by region), and 385 awake perennial sprouts
  starved outside winter in year 3.
- **W2.1 under the new laws.** The seasons lab's gate passes on its five
  seeds under the year-mean check, 10 of 10 criteria each. The seasons
  lab's own held-out seed 20261231 also passes, but it had already failed
  under the old finite-water check before that check changed, so it
  confirms nothing new
  ([calibration](../superpowers/evidence/2026-12-18-island/calibration.md#the-w21-gate-under-the-year-mean-check-19-dec)).
- **The W6 trip** verifies all fourteen chains on the re-scouted route:
  298 commands, 68 saved intervals
  ([trip](../superpowers/evidence/2026-12-15-w6/trip.md)).
- **The water budget** on candidate 3, admitted rain and snow in years 2
  and 3 (`budgets.csv` of each recording): transpiration 1.1–1.5% in
  year 2 and 1.9–2.2% in year 3; baseflow 224–263 m³ a year into pools and
  71–86 m³ to the sea; seepage onto land 3,597–3,853 m³ a year.

## Rulings

### Decided by Jérôme

- Same places, new shapes; no traps; spill head 125; the four-season
  climate, the species values and the plum on the island (W2.1 design).
- 18 December: baseflow and transpiration; a rain trim only if those two
  left flooding failing. No rain trim was applied.
- 18 December: land sheets pour off their lip (liquids law 10, option A).
- 19 December: adopt the router fix with the sheet drain.
- 19 December: W2.1 judges finite water on year means (option A).
- 19 December: item 3's end-of-year living rule applies to perennials
  only; item 8 judges the named bodies only; candidate 2b counts toward
  the stop rule; the transpiration target becomes "a few percent" of rain
  and snow, since 20–35% needed about ten times a real crown's rate.
- 19 December: item 2 gates temperature and precipitation and reports
  snow, ice, frozen ground and summer drying (option A, after the drying
  breakdown in the [gate](../superpowers/evidence/2026-12-18-island/gate.md#where-the-island-dries-in-summer)).

### Claude's calls

Each gives its cost if it is wrong. Jérôme approves them with the look.

**Approach and island data**

- **Reshape the installed island in place on a branch**, drafted in a
  throwaway spike copy while W2.1 finished. *Cost if wrong:* an import
  step per candidate.
- **The gate is Claude's proposal**, written before any result. *Cost if
  wrong:* Jérôme changes a criterion, and the gate is judged again.
- **The flood limits stay as written before results.** Two spike rounds
  failed them; they were not loosened. *Cost if wrong:* extra terrain and
  law rounds, which happened.
- **The island-wide drainage rule** (no open bed more than about 6 m from
  a step) came from the first spike probe, before any law change. *Cost
  if wrong:* more terraces than the look needs.
- **Candidate 2 was imported over 1b.** It halved the melt peak, but its
  two short straight rills to the south beach are a look follow-up.
  *Cost if wrong:* Jérôme prefers the curves, and the rills meander in a
  later data change with a full re-pin.
- **Founder data was fixed, not the invariants skipped.** 31 founders and
  stands moved 0.5–1 m onto supported flat ground, and the plum's stages
  became 7 layers tall. *Cost if wrong:* none found.
- **The berry founder `ent_000010` dies of age near day 75**, at its
  species' lifespan, whatever its opening age. The species persists.
  *Cost if wrong:* the home berry bush is gone in year 2.
- **The tilled bed** is three crown cells, surface only, rather than wider
  sowing soils for the seed items. *Cost if wrong:* another fingerprint
  re-pin, and the kitchen knoll loses three peat cells.
- **A loader guard for water markers** was added with the pond's name fix.
  *Cost if wrong:* none.

**Water laws**

- **The seepage-face rule**, side faces with the level below the bed's
  top, because lakes, streams and sheets share the kind `pool` and cannot
  be told apart by kind. *Cost if wrong:* a new receiver rule.
- **A body standing on land receives no baseflow** through any face. A
  first version excluded formed IDs instead and let a spilled authored
  pond receive. Requiring each face to touch opening water was dropped: a
  lake risen one layer would get nothing exactly when groundwater is
  highest. *Cost if wrong:* a flooding body loses drainage while it floods,
  which is intended.
- **Frozen pools and a sea lying on a bed receive nothing.** *Cost if
  wrong:* small.
- **Transpiration's draw formula** (per canopy cell, warmth and light) and
  **its stop** (400‰ or the highest minimum rooted there, after
  evaporation). *Cost if wrong:* a weaker sink; the stop can move toward
  200‰.
- **No transpiration from frozen ground.** *Cost if wrong:* none.
- **The land-sheet class follows the cells' origin, not the body's ID,**
  and is all or nothing. *Cost if wrong:* a sheet with one opening-water
  or dug cell stays pinned at 125 mm.
- **Frozen land sheets pour.** *Cost if wrong:* none for the gate.
- **The router fix keeps an offer the column already holds** (a real
  hollow's), with its amount and age, and tolerates a column queued
  twice. The queue stayed at most 160,639 entries against a checkpoint
  limit of 41,951,232. *Cost if wrong:* a stale offer waits one more walk.
- **The router fix stays in soil law 6** without a version bump. *Cost if
  wrong:* a store saved under the branch's earlier soil 6 replays
  differently; such stores are not supported.
- **The constants keep their starting values:** `baseflowRate` 4,
  `transpirationRate` 1,000, stop 400‰. No screened value of either, nor
  a rain trim down to one half, passed the 15-day rule; the two law
  changes did. *Cost if wrong:* a re-tune and a new candidate.
- **Only finite water moves to year means** in `verify-seasons`. *Cost if
  wrong:* Jérôme widens it.

**The gate as built** (`verify-island`)

- **Calendar days** from the 06:00 opening. *Cost if wrong:* none; without
  it the season windows are six hours off.
- **Flooding counts film** of 125 mm or more, the depth at which plants
  drown, because the 256-body limit can leave a pool as film. *Cost if
  wrong:* none.
- **Flood runs are judged in years 2 and 3 only.** A run from year 1
  counts from day 60. *Cost if wrong:* a year-1 flood goes unflagged.
- **A perennial with no adults at the end of day 119 fails** item 6.
  *Cost if wrong:* none.
- **Places 30 m apart** use the horizontal distance between germination
  supports. *Cost if wrong:* none.
- **Nutrients are judged island-wide**; per-region values are reported.
  *Cost if wrong:* a regional nutrient drain hides in the total.
- **Starvation past the sprout stage is reported, not gated.** It reads 0
  on every climate. *Cost if wrong:* none today.
- **The repeat and the held-out run only on the final candidate.** *Cost
  if wrong:* none; the repeat checks the kernel, not the terrain.

**Re-recording**

- **Every W6 source moved to the nearest existing equivalent**, and the
  window pier, cloth, glued wall and shelter bed moved 6 m west to the
  flat yard, which puts the roof in the southwest weather region. *Cost
  if wrong:* a re-scout, which is data only.
- **The kiln stands at (259,29,260)**, off the stump seat. *Cost if
  wrong:* none for the chains.
- **The harvest loop checks all three crops and allows 24 daily checks**
  (it was 12, flax only). The crops mature on day 14.1. *Cost if wrong:*
  none for determinism; about 10 days of slack remain.
- **The crops walk** goes herb → mushroom → flax → wheat from exact
  standing spots, north of home. *Cost if wrong:* the walk's numbers.
- **The action index** (`chains.csv`) is rebuilt by
  [`make_index.py`](../superpowers/evidence/2026-12-15-w6/make_index.py),
  which carries the editorial chain column over by aligning the two
  routes. *Cost if wrong:* a few rows sit under a neighbouring chain.
- **The breach smoke pins** follow a trace of the Go breach run: the pond
  at 2,622 mm after the bank dig, and the lake's falls into
  `wb_river_08`. *Cost if wrong:* none; they match `TestBreachScriptCompletes`.
- **The viewer reads a land sheet from the body's ID** (below). *Cost if
  wrong:* falls show early on a filling split part or dug pool.

**Test and fixture rulings.** These change no behaviour.

- The checkpoint ceiling (above). *Cost if wrong:* holding the old budget
  needs a new fields encoding.
- `apps/mind` test constants follow the re-pinned shared fixture
  `Observation/dig-and-build.json`; `apps/mind/src` is untouched. *Cost
  if wrong:* two test files revert.
- Synthetic test worlds keep a 375 mm spill head
  (`SyntheticWaterLiquid`), and `blockstest.W6Climate` gives scenarios
  built on the island manifest W6's mild, winterless climate. The island's
  own tests read the installed values. *Cost if wrong:* no synthetic test
  checks a 125 mm head, and those scenarios no longer see winter.
- Layouts derived from the island start without its seed lots, as they
  already started without its founders. *Cost if wrong:* none.
- Island tests whose features are gone were rewritten or dropped: the
  bridge-deck walk (no deck), the shared-lip case (no island lip feeds
  two falls) and the occluded-prop case. Synthetic tests still cover
  them. *Cost if wrong:* those rules lose their island case.

## Known limits

- **Step lips dry in summer.** Summer drying fails W2.1's under-5% rule in
  every region of every climate: 6.4–19.4% of open bed-days sit below
  200‰ at 12:00, and 14.9–19.4% in each climate's driest region. More than half of those bed-noons are the upper bed of a
  stepped patch. Each 2 m patch has one water table, set from its mean bed
  elevation, and capillary rise reaches a zone only within 250 mm of the
  table. In summer the table falls out of reach of the bed 0.5 m above the
  step. Flat grass alone also exceeds 5% in some region on every climate
  (up to 11.7%), so gating the rule would need a soil change as well
  ([gate](../superpowers/evidence/2026-12-18-island/gate.md#where-the-island-dries-in-summer)).
  This is a limit of soil law 6, reported, not gated.
- **The viewer guesses land sheets.** It does not hold the opening, so
  `pourWithoutHead` (`apps/web/src/scene/render/falls.ts`) reads a pool
  with a `wb_f` ID whose lips all lie in its anchor's layer as a sheet. A
  part split off an opening body in its own bed, or water in dug cells,
  reads as one too, so while such a pool fills, its falls show up to one
  head early. The alternative, a derived flag on `WaterBody`, was not
  taken: it would change published state after the gate recordings had
  started and churn every fixture.
- **The W6 trip runs into summer.** Under four seasons the sown crops
  mature on day 14.1, and the oak first offers sap between days 15.2 and
  16.2 (the design aimed for about day 14). The trip ends on day 16.7; on
  the old island it ended on day 13.7. The tilled bed's west cell
  (262,26,278) is the drought canary: in a probe of an earlier draft of
  the route its flax came under drought stress 2.8–3.8 days after the
  harvest, and the gate finds the bed dry on 9–19 of its 30 judged summer
  noons. A climate or vegetation change that delays maturity by about
  three days would harvest that flax under stress.
- **The iron stop is 122.7 m from spawn**, at (−102.75, 10, −63.75),
  against the design's aim of about 100 m (the old route's farthest stop
  was 115.2 m). It is the nearest spot on foot that sees a whole
  three-cell granite seam, found by a scan of every such seam for the
  prospect walk. A nearer single iron cell was not searched for.
- **Transpiration is small.** About 2% of rain and snow in year 3, as
  calibration predicted from canopy cover. Baseflow carries a few hundred
  m³ a year while seepage onto land stays near 3,700 m³, so the design's
  "seepage well below today's" is not met. Flooding passes through the
  land-sheet drain and the router fix, not through these sinks.
- **Checkpoint timing.** The opt-in `SYMBIOS_CHECKPOINT_TIMING` check (not
  in `make test`) measured 16.0–17.1 ms at tick 51,000 against 10.2 ms on
  the old island, on a machine with a load average of about 10. It was
  not re-measured on an idle machine.

## Consequences

- The installed island has four seasons, snow, ice and dormancy, and
  every winter rule of ADR 0022 now acts on it.
- Every island pin was re-recorded once on the frozen island: fingerprints,
  bundle hashes, stream and snapshot fixtures, home-valley checks, the
  example scripts, the W6 trip and the crops walk.
- `island-seasons` stays as a vegetation case. It applies the seasons
  lab's climate to an island that already has it.
- In the spike's first probe the kitchen-garden carrot founder died of
  cold on day 2.5: the opening is 3–4 °C and carrots wait for 12 °C. Its
  seed lots carry the species. This was not re-measured on candidate 3.
- Awake perennial sprouts starve outside winter, 270–324 a gate climate
  in year 3 and 385 on the held-out one, almost all under shade on the gate
  climates. This is crowding, reported as in W2.1.

## Alternatives

- **A second lab world swapped in later.** The runtime derives the export
  path from the world ID, so it needed plumbing thrown away at the swap.
- **Tuning species values on the old terrain.** Six homeostasis
  candidates tried it. The causes were terrain and climate.
- **A rain trim.** Rain ×0.5 met the 1% area limit but not the 15-day
  rule, and a trim is a rain-law and contract change.
- **Stronger sinks.** Every lever at once (baseflow ×100, transpiration
  ×10 and rain ×0.5) still left 448 beds flooded too long.
- **A derived land-sheet flag on `WaterBody`** for the viewer (see Known
  limits).
- **Gating summer drying.** It needs one water table per bed or wetter
  soils on the step lips, which is a soil-law or data change.

## Open

- Jérôme's approval of the look, the gate and the merge.
- `make ci` with Postgres has not run on this branch
  ([review record](../reviews/2026-12-18-island-redesign.md#4-release-checks)).
- The look follow-ups: the two straight south rills, and camera
  bookmarks not yet reviewed in a browser.
- The island's media in the wiki (places, the day and year films, the
  flats) still show the old island and are labelled so. The workshop
  film and stills were re-shot, and a top-down map was added.
