# Island redesign (W2.2): design

Date: 17 December 2026. Status: written by Claude while Jérôme slept. He said to dive in and make the calls, so every decision below that Jérôme did not make is marked *(Claude's call)*.

## Intent

Jérôme asked for this in his own words: "redo the island with all we learned and make it a pleasant habitat for all species, with variations so it's interesting to look at, but also complete for the creature to explore and build on."

Earlier he set the standard for the island:
- "Each species can thrive and survive each year. Of course I expect some death during hard times (winter), but spring should fix that always."
- "There should be minimum flooding. The ground composition and shape (river etc.) should handle the water naturally, with very limited flooding."

The installed island fails that standard today:
- Under today's climate, 6 of 13 species die out on all five test climates: berry, carrot, flax, herb, mushroom and wheat. The oak dies out on four.
- Under the four-season preview, every annual and the mushroom are gone by day 40.
- It has 884 trapped columns and 6 trapped pools. The home meadow hollow next to spawn floods for good.

W2.1 (four seasons, ADR 0022) and the island-homeostasis attempt (six failed candidates, branch `island-homeostasis`) showed why:
- Water is trapped wherever a pool's outlet is level with its banks.
- Flat ground stays waterlogged.
- Annuals need open, well-drained ground of their own.
- The old climate kept the soil wet all summer.

## Decided by Jérôme

These come from the W2.1 design, "After W2.1: the island redesign":

- **Same places, new shapes.** The home, oak, quarry, clay pit, lake, pond, river, fields, orchard and beehive meadow keep their cast and rough layout. Shapes, heights and exact positions move as drainage needs. The W6 trip, example scripts and fixtures are re-scouted and re-recorded.
- **No traps.** Every land column has a path to the sea that never climbs. Every pool's outlet notch sits at least one layer (0.5 m) below its other banks. A build check enforces both.
- **The island's `spillHeadMm` drops from 375 to 125.**
- **The island installs the four-season climate**, the new species traits and the `seasonlab` species values, including the plum.
- **Fungi need no light.** W2.1 already made the mushroom light-independent.
- From this request: every species thrives and survives each year, the island is varied and good to look at, and the creature can explore it and build on it.

## Goals

1. **Every species lives on the island year after year** on the five gate climates. That covers all 14: carrot, berry, oak, shrub, pine, birch, round, maple, apple, flax, wheat, herb, mushroom and plum.
   - Winter kills annuals and mushrooms, and some seedlings.
   - Spring always brings every species back.
2. **Minimal flooding**, handled by shape and soil:
   - no traps;
   - pools drain through notches;
   - rivers step down to the sea;
   - flats where plants need dry roots are broken into terraces.
3. **Variety you can see across a year.** These are distinct places with their own plants, ground and water:
   - snowy summits;
   - a dark evergreen highland;
   - a golden autumn wood;
   - an orchard in blossom;
   - stepped golden fields;
   - a heath;
   - a marsh lagoon;
   - dunes and beaches;
   - a lake with an islet, waterfalls and sea cliffs.
4. **A complete home range for the creature.** Everything the fourteen W6 chains need is within reach of spawn on foot. A drained, flat building ground sits beside the cabin. There are more places and materials to discover farther out.

## Non-goals

- **No kernel law changes**, except the two water laws in [Water balance](#water-balance-added-18-dec), which Jérôme decided on 18 Dec after the first gate. Otherwise this is data: terrain, manifest values and founders. Any other law change found necessary is a stop-and-report finding. The only exception is pipeline authoring support, such as new surface names in the TS terrain pipeline.
- No change to the volume (512 × 80 × 512 blocks of 0.5 m), the camera or the formats.
- No creature cold effects, mind work, or new recipes or species beyond the plum that `seasonlab` already has.

## Anti-goals

- **A green gate on an ugly or barren island.** Examples: every species confined to a few lab boxes, or the island flattened into staircases everywhere. Terraces belong where annuals and mushrooms live; elsewhere the land keeps natural forms that drain.
- **Passing by luck on one climate.** Each species needs habitat in several separate places, so one region's weather cannot wipe it out.
- **A home valley that floods,** which is what the homeostasis attempt shipped.

## Approaches

*(Claude's call; Jérôme handed over the how.)*

1. **Reshape the installed island in place on a branch, proving it in the lab before re-recording** (chosen).
   - The generator (`assets/source/terrain/island.terrain.ts`) is rewritten without the frozen 64 × 64 home-valley core.
   - Ecology is judged with World Lab recordings of the installed island.
   - Pins, the W6 trip and the fixtures are re-recorded once, after the terrain and founders are frozen.
2. **Build a second lab world and swap it in later.** Rejected:
   - The runtime derives the export path from the world ID, and the asset pipeline reads `worlds/island/entities.json` for every terrain file.
   - So a second world means new plumbing that is thrown away at the swap, and it gives nothing the branch does not.
3. **Keep the terrain and tune species values until things survive.** Rejected:
   - The homeostasis attempt tried this for six candidates.
   - The causes are terrain and climate (traps, waterlogged flats, the pinned valley).

Speed (*Claude's call*): the terrain is drafted and tuned in a throwaway copy of the repository while W2.1 finishes. The frozen result is then brought onto the `island-redesign` branch, cut from `main` after W2.1 lands.

## The island

The volume, origin and 1 m authoring grid stay. Heights stay in 0.5 m steps. Coordinates are world metres: +x east, −z north. The island stays about 226 m across inside the 256 m grid.

### Places (same places, new shapes)

| Place | Where (approximately) | New shape *(Claude's call unless noted)* |
| - | - | - |
| Home | spawn (0.5, 2.5) | A south-facing valley. The cabin stands on a drained flat terrace about 16 × 16 m, which is also the workshop yard. The old oak stands on a knoll to the north-west. The berry bush sits beside a terraced kitchen garden of carrots and herbs. The pond lies in a hollow whose notch outlet starts a brook to the sea. Nothing in the valley is trapped. |
| The Spine | north | A terraced range with summits to about 23 m. It holds the spring, the cave mouth, the ruined watchtower and snow in winter. |
| Upland lake | (50, −44) | The lake and its islet. Its outlet notch sits one layer below its banks and feeds the river. |
| River | spring (4, −70) → lake → estuary (116, −4) | Channels stepping down through notched pools with waterfalls. No pool is closed. |
| Quarry | (54, −81) | Stone and ore on the Spine's east flank. |
| East plateau | orchard (39, 25), beehive meadow (74, 40), stone circle (80, −6) | The orchard holds apple and plum. The beehive meadow becomes a heath of berry and shrub. |
| South-east headland | arch (94, 72) | Cliffs and the arch. |
| South fields | (4, 58) | Stepped annual terraces of wheat, flax, herb and carrot on peat or loam. They step down to the dunes and the beach cove with the shipwreck (18, 92). |
| South-west wood | birch, maple and round trees | An autumn wood with a mushroom glade. |
| Clay pit | (−30, 86) | Becomes an open clay bank cut into a slope. Today it is a 244-column trap. |
| Lagoon marsh | (−86, 70) | Opens to the sea, so it is part of the sea and not a trap. A reed margin of shrubs grows along it. |
| West highlands | pine | A sheltered deciduous grove with the mushroom glade (−74, −22), beside a small brook that keeps it moist. |

### Water and drainage

**No traps** (Jérôme's decision), checked by `worldlab traps` with two zeros: 0 trapped columns and 0 trapped pools.
- Every pool's outlet is a notch at least one layer below its other banks:
  - the lake;
  - the pond;
  - each river pool;
  - every new pool.
- Every land column drains to the sea without climbing.
- This check becomes a test on the committed export, so a later edit cannot bring a trap back. *(Claude's call: a Go test in `cmd/worldlab` or `internal/blocks` that runs the same check on the committed island.)*

**Spill head 125 mm** (Jérôme's decision), equal to `minDepthMm`.

**Every slope drains** *(Claude's call, from the first island probe)*:
- No open bed sits more than about 6 m, along its fall line, from a step down toward the sea or a channel. That is the `seasonlab` rule: its land falls in terraces at most 12 blocks wide.
- The first island draft kept broad flats. From autumn day 35, rain on saturated and then frozen ground formed 125 mm sheets there, on about 28% of open ground. A sheet at the minimum depth cannot pour any lower when the spill head equals the minimum depth, so it stood all winter.
- In voxel terms this is gentle, rolling ground with curving step lines, not staircases.
- The building yard is the one deliberate flat.

**Terraces where roots need to dry** *(Claude's call, from W2.1 and the spike)*:
- Annual and mushroom ground steps down 0.5 m about every 2 m along its fall line.
- A flat drains only from its edges. In seasonlab, only the first 2 m above a step dried in time for spring, and flats stayed above 900‰ for 12–17 days after the thaw.
- Trees, berries and shrubs tolerate moisture up to 1000‰, so their ground keeps natural slopes. Their only hazard is standing water of 125 mm or more, which the no-trap rule prevents.

### Soils

The island keeps its own soil profiles *(Claude's call)*.
- **Annual terraces:** peat or loam. Peat holds 180 mm, so the terrace stays above 200‰ through the dry summer.
- **Woods:** forest floor.
- **Heath and meadows:** grass or meadow grass.
- **Marsh:** marsh.
- **Barrier bands:** sand, gravel or stone. These materials are not in any species' allowed soils, so nothing can establish there.

The authoring pipeline gains `peat`, `loam` and `gravel` surfaces if the terrain needs them.

**Starting groundwater:** the builder picks it, wet or as today, whichever gives a calmer year 1. Only years 2 and 3 are judged.

### Habitats

*(Claude's call, from the lab.)*

| Group | Habitat | Places (at least three apart, where it fits) |
| - | - | - |
| Wheat, flax, herb, carrot | Open, unshaded terraces on peat or loam, each species in its own plots. | South fields (main), the home kitchen garden (carrot, herb), an east-plateau terrace (wheat, flax) |
| Mushroom | Moist, sloped ground under overlapping deciduous crowns, near water but not in it. | West glade, a south-west wood glade, a north grove under the Spine near the spring stream |
| Berry, shrub | Heath and edges, kept apart from the annual plots. | Home, beehive heath, wood edges, the reed margin by the marsh |
| Oak | Parkland and knolls. | The home oak, home parkland, east plateau |
| Pine | Highlands and the Spine's slopes. Evergreen, it carries the winter colour. | West and north |
| Birch, maple, round | Autumn wood and north woods. | South-west, north |
| Apple, plum | The orchard, plus scattered trees. | East orchard, home, south-west |

**Keep annuals clear of perennials** *(Claude's call)*. Dispersal radii are 3 blocks for annuals, 6 for berry and shrub, and 10 for trees.
- Each annual terrace block is ringed by at least 6 blocks (3 m) of barrier soil, water or a riser of bare stone.
- It sits at least 12 blocks (6 m) from any ground where a tree could stand.
- Perennials crept onto the seasonlab annual step by day 163, so the barrier is what keeps the plots open for three years.

**Founders and redundancy:**
- Each species starts with founders in every habitat place listed above.
- Annuals are founded as mature or fruiting stands, plus seed lots, so the creature can harvest wild seeds on day 1 (W6 chains 8, 10 and 13).
- The total plant count should stay near today's 1,268 *(Claude's call)*, keeping checkpoints and recordings small.

### Climate

- The island installs the `seasonlab` climate exactly: weather 2 curves, the `quadrants` region layout, and winter switched on with the W2.1 winter values. *(Jérôme's decision; using the exact values is Claude's call.)*
- Weather depends on the seed and the region, so the island's climate table should match `seasonlab`'s.
- `worldlab climate -world worlds/island` must show the W2.1 check table on all four regions before any ecology run.

### Creature completeness

These ensure the island stays a working home for the creature (*Claude's call*, from the W6 route).

**Reachable on foot from spawn**, with the climb counted as walking distance:
- the oak (twigs, and sap by about day 14). *Measured after Task 4:* on the re-scouted W6 trip sap first arrives between days 15.2 and 16.2, and the trip ends on day 16.7, early in summer. It used to end on day 13.7;
- the pond, holding at least 36 L of reachable water;
- wild flax, wheat, herb and mushroom stands;
- stone and ore (the quarry);
- logs (driftwood, or young pines a knife can clear);
- sand;
- clay;
- reeds (shrubs);
- coal in limestone and iron in granite;
- a dirt bed that can become mud.

**Distances:**
- Aim: every need within about 100 m of spawn.
- Today's route reaches 112 m.
- The home range (oak, pond, garden, yard and the wild annuals) stays within 50 m.

**Walkable:** every place in the table above can be walked to. The navigation conformance tests pass, and the island-blocks stair checks are rewritten for the new home.

**Spring start:** the W6 trip begins on day 0, the spring equinox. On days 0–14:
- the pond holds liquid water;
- wild annuals are harvestable;
- the oak's sap clock runs.

## The gate

*(Claude's call.)* Jérôme said the homeostasis pass criteria still awaited him. These are proposed, and he approves them with the look.

**Runs**
- Each gate climate (20261207, 20261208, 20261211, 20261219, 20261220) records 180 days of the installed island: years 1–3, no creature, daily checkpoints.
- Recordings must stay small enough that five fit on disk at once *(at most 3 GB each)*, for example by sampling the per-plant tables daily.

**A climate passes when all of these hold:**

1. **Build:** the committed export has 0 trapped columns and 0 trapped pools.
2. **Climate:** the W2.1 temperature and precipitation rows hold per region, as `verify-seasons` computes them. Snow, ice, frozen ground and summer drying are reported, not gated. *(Decided by Jérôme, 19 Dec: option A.)*
   - Those four rows were tuned on `seasonlab`'s meadow and pond. W2.1 met its summer-drying rule there only with peat plots; the island is mostly grass and forest floor.
   - On candidate 3, drying fails W2.1's under-5% rule in every region at 14.9–19.4%. Most of it is the upper bed of each one-block step, where one water table per patch leaves the bed out of capillary reach in summer. That is recorded as a known limit of soil law 6 ([gate](../evidence/2026-12-18-island/gate.md)).
   - Cost if wrong: a dry summer on the island is caught only in the report.
3. **Every species survives every year.**
   - For all 14 species, living plants plus seeds in the ground are above 0 on every daily sample.
   - For every perennial species, living plants are above 0 at the end of days 59, 119 and 179. The annuals and the mushroom overwinter as seed, so the first line judges them. *(Decided by Jérôme, 19 Dec.)*
4. **Spring brings them back:**
   - every annual and the mushroom germinates from seed within spring days 0–14 of years 2 and 3;
   - every species has at least one fruiting plant in years 2 and 3.
5. **Winter deaths are only the expected ones.** As in the W2.1 plants criterion:
   - no cold or frost death of a perennial;
   - no starvation while dormant or on winter days;
   - annual and mushroom cold deaths are reported, not gated.
6. **Thriving, not hanging on:**
   - each perennial species' adult count (young, mature and fruiting) at the end of day 179 is at least half its count at the end of day 119;
   - each annual and the mushroom germinates in at least two separate places in each spring of years 2 and 3.

   Separate places means germinations at least 30 m apart. *(This guards against luck.)*
7. **Minimal flooding.** Counted ground is the open land at the opening: top faces not under a water body.
   - On every day of years 2 and 3, standing water of 125 mm or more covers at most 1% of counted ground.
   - No counted bed stays flooded for more than 15 days in a row.
8. **Steady stocks.** Year 3 against year 2:
   - per region, groundwater and soil water within ±10%;
   - soil nutrients within ±10%;
   - the year-mean level of each named body (the pond, the lake and the sea) within ±50 mm. Stream segment bodies merge and dry, so they are not judged. *(Decided by Jérôme, 19 Dec.)*

   This follows the homeostasis check. Spring flooding and winter ice make each year vary, so annual means are compared.
9. **Repeatable:** a second recording of one seed matches checkpoint for checkpoint, as `verify-seasons -repeat` does.

**The island passes** when all five climates pass.
- Then the held-out climate 20261231 is run once and reported, never tuned against.
- If it fails, the result goes to Jérôme.

**Tool:** a `verify-island` command recomputes every criterion independently from the recording's checkpoints, as `verify-seasons` does, and only a zero exit counts. It should reuse the `verify-seasons` criteria where they apply.

**Stop rule:**
- At most four full candidates: complete five-climate recordings.
- Iterate within a candidate on `season-probe` runs of 60–90 days.
- If candidate four fails, stop. Record the failure, its diagnosis and the options for Jérôme. Do not loosen a criterion to pass.
- **Spent so far** *(Decided by Jérôme, 19 Dec: c2b counts)*: candidate 1 and candidate 2b, both under the old laws. Candidate 2 was stopped at 5% and is not a complete recording. Two candidates remain.

## Re-recording

This happens once, after the terrain and founders are frozen. Freeze first: any prop change renumbers the `scn_` IDs.

- **Mechanical pins:**
  - the block fingerprint and bundle hashes;
  - the committed export;
  - the stream fixtures and the snapshot fixture;
  - `contracts/v1/fixtures/valid/WorldManifest/island.json`, kept byte-equal to the manifest;
  - the web and contracts tests.
- **Home-valley tests:** entity heights, the cabin plot and the stair routes are rewritten for the new home.
- **The W6 trip:** re-scout `workshop_route.go`, regenerate `commands.jsonl`, and `verify-workshop` must exit 0 on all fourteen chains.
- **Other walks:** the crops walk, the example scripts (oak walk, dig and build, breach, prospect, workshop) and the smoke test.
- **Docs:**
  - ADR 0023 (island redesign, data only);
  - a review record with the viewer instructions and the gate evidence;
  - the wiki roadmap and island pages;
  - `AGENTS.md` and `README` commands;
  - the world-first plan.

## Water balance (added 18 Dec)

**What the first gate showed.** Candidate 1 passed the climate table, spring regrowth, fruiting, perennial winter survival and the build check on all five climates, but flooding failed and grew year on year. Its water budget on climate 20261208 in year 2, over about 39,500 m² of land:

| | m³ per year | share of rain and snow |
| - | - | - |
| Rain and snow in | about 35,000 (about 880 mm) | 100% |
| To the sea through streams | about 27,000 | 77% |
| Soil evaporation | 5,400 | 15% |
| Open water and film evaporation | 450 | 1.3% |
| Plant uptake | 130 | 0.4% |
| Groundwater to the sea | 60 | 0.2% |
| Groundwater stock | +380 (+4.6% a year, still rising in year 3) | |

Groundwater's only real outlet is seepage back onto each patch's lowest bed (about 3,800 m³ a year). The 60-day year packs a year's rain into 60 days, about 15 mm a day, while evaporation and plant uptake run at real daily rates, about 2.5 mm a day together. Most rain therefore runs off, flats that cannot shed it fast enough flood, and the water table keeps rising. Terrain shaping cannot fix that.

**Decided by Jérôme (18 Dec):** groundwater drains into streams (baseflow), and plants drink (transpiration). Rain is trimmed only if those two leave flooding failing.

1. **Baseflow** (the groundwater part of the soil law, 5 → 6).
   - A patch's groundwater discharges into a water body (a pool or the sea, of water; never a fixed spring) through a **seepage face**: a permeable bed of the patch that touches the body through a side face, where the body's level is below that bed's top. Incised channels, lake shores and the coast qualify. A sheet lying on top of the ground does not, because its level is above its beds' tops. Baseflow must never feed a flood.
   - The rate grows with the contact faces and with the head above the body's level. It is capped by the water above that level and kept as a per-patch fractional allowance, as the coastal release is now. The coastal release becomes the sea's case of this rule.
   - The water joins the body at the contact. The budget gains a groundwater-to-body flow beside groundwater-to-sea.
   - Calibration target, left to the builder: on the island, each region's groundwater stock in year 3 within ±5% of year 2, and seepage onto land well below today's.
2. **Transpiration** (the vegetation law, 4 → 5).
   - Each active plant draws water beyond its growth demand. A dormant plant or a bare deciduous one draws none. The draw grows with the plant's canopy, its light and warmth, and comes from its root zone.
   - The draw stops while that zone's fill is at or below a threshold, as stomata close in dry soil. Transpiration alone can never push a zone toward the W2.1 drying limit (200‰).
   - It never causes stress. The drought limit still compares uptake with the growth demand only. Transpiration also relieves waterlogging.
   - The water leaves the world. The budget gains a transpiration flow.
   - Calibration target: island-wide transpiration a few percent of rain and snow over years 2 and 3, largest in summer, none in winter dormancy. The first target, 20–35%, needs about ten times the real top rate per crown, because the crowns cover too little of the island; calibration screens measured 2–8% *(Decided by Jérôme, 19 Dec)*. The adopted rate measures 1.1–2.2% on gate candidate 3 ([ADR 0023](../../adr/0023-island-redesign.md)).
3. **Rain trim** (island climate data, only if needed): one uniform factor on the island's precipitation, keeping each season's share. Snow and the other climate tables are reported.

**Consequences.**
- New law versions, a fresh store, and a checkpoint format bump if new state is added.
- ADR 0023 records the laws, their constants and their calibration.
- Both laws are shared with `seasonlab`, so the W2.1 seasons gate (`verify-seasons`, five gate seeds, held-out 20261231 once) must still pass all ten criteria under them. So must the island gate.
- Calibration uses the island season probe with the gate's film-inclusive flood measure, imported from the spike.

## Sheet drain (added 18 Dec, after calibration)

**What calibration showed.** No setting of baseflow, transpiration or rain screened on climate 20261211 meets item 7's 15-day rule. Even every lever at its strongest leaves 448 beds flooded too long ([calibration](../evidence/2026-12-18-island/calibration.md)).
- Almost every long flood is a sheet one layer deep, 125–130 mm, held at a terrace edge.
- Its spill level is its lip's layer bottom plus the 125 mm spill head. That equals the minimum depth, so the sheet can never pour.
- Sheets form in the wet autumn and stand through the frozen spell, which lasts about 20 days.

**Decided by Jérôme (18 Dec): option A.** Sheets on the land pour off their lip, under liquids law 9 → 10.

The scope is Claude's call, recorded as a ruling with its cost if wrong:
- **The rule.** A land sheet is a finite body whose cells all lie in one layer, every one of them air at the opening.
  - A land sheet's spill head is 0: it pours everything above its lowest counted lip's layer bottom.
  - Every other body keeps its liquid's `spillHeadMm`: the sea, springs, installed pools and streams, pools deeper than one layer, and water in cells dug out of the ground.
- **Origin of the cells, not of the body's ID.** A part split off an installed body, or a refilled stream segment, sits in cells that were water at the opening, so it keeps its head. The screened prototype used formed IDs instead.
- **All or nothing.** One opening-water or dug cell keeps the whole body at 125 mm. Cost if wrong: such mixed sheets stay pinned.
- **Frozen sheets.** A frozen pool's water keeps flowing beneath its ice (law 9), so a frozen land sheet with a lip pours too.
- **No new state.** The class is derived from the cells and the opening on every use. The checkpoint and the contract shapes are unchanged.
- **What changes outside the kernel.** The manifest's `spillHeadMm ≥ minDepthMm` stays for every other body. Its description and the README's flow rules gain the land sheet. The viewer's fall drawing, which waits for a pool to rise a spill head above its lip, must learn the rule.

**Not sufficient alone.** On 20261211 the prototype leaves at least 162 beds flooded longer than 15 days.
- They lie in 13 sheets on flats at the foot of terrace risers, out of reach of any lip.
- 152 of them already flooded that long without the sheet drain.

Scratch screens found what clears them ([calibration](../evidence/2026-12-18-island/calibration.md)): baseflow ×100 does not, and the cause is the runoff router.

**Gate wording** *(Decided by Jérôme, 19 Dec)*: item 3's living-plant rule applies to perennials only, and item 8 judges the named bodies only (see The gate).

## Router fix (added 19 Dec)

**What the screens showed.** The flats' sheets begin as film. A runoff walk with an outlet takes in a lower column already holding a full layer of film, such as the first bed below a terrace riser, which catches the upper terrace's runoff faster than its own walk routes it on. The walk leaves that column its layer, and `finishFilm` offers the layer to the liquid writer as a pool. The pool spreads along the riser's foot as a sheet with no lip in reach.

**Decided by Jérôme (19 Dec): adopt the fix, with the sheet drain.** Each fails item 7's 15-day rule alone on 20261207, 20261208 and 20261211. Together they pass on all five gate climates in scratch screens. The W2.1 seasons gate passes under them on 20261207, 20261208, 20261211 and 20261220, and fails on 20261219 and the held-out 20261231 on finite water: law 10 lets the lab's pools drain below the ceiling the old check relied on ([calibration](../evidence/2026-12-18-island/calibration.md)).

**Decided by Jérôme (19 Dec): option A.** The W2.1 check judges finite water on year means: the mean of the 60 day-end stocks of year 3 within ±10% of year 2's. Soil water, groundwater and snow keep their single-day checks. Day 179 against day 119 stays in the table, reported. The held-out 20261231 had already failed under the old check when this was chosen, so its result under the new one confirms nothing new.

The scope is Claude's call, recorded as a ruling with its cost if wrong:
- **The rule.** When a walk with an outlet finishes a column below its contour that holds film, the column keeps its film, offers no pool, and is queued for its own walk. That walk drains it to its own outlet or, in a real hollow, offers the pool.
- **An offer the column already holds** (a real hollow's, made by its own walk) keeps its amount and age. Cost if wrong: a stale offer waits one more walk.
- **A column can be queued twice** (its first seed and the hand-off). The second turn finds it not routing and skips it. The checkpoint carries both.
- **No new state, no new version.** The fix stays in soil law 6, which began on this branch and has not been released; nothing recorded under it is committed. Cost if wrong: a store saved under the branch's earlier soil 6 would replay differently, and such stores are not supported (current-only).

## Versions

New island data needs a fresh store: a new bundle, schedule data and export. The two water laws bump the soil law (5 → 6) and the vegetation law (4 → 5); the sheet drain bumps the liquids law (9 → 10); the router fix stays in soil law 6.

## Acceptance

1. The gate passes on five climates, and the held-out result is reported.
2. `make ci`, `make race` and `make smoke` pass. Skipped Postgres tests are reported as skipped.
3. The W6 trip's fourteen chains verify.
4. Jérôme approves a year on the island in the private viewer, then approves the merge. Nothing merges to main without him.

## Left to the builder

- The exact shapes, heights and coordinates of every place.
- Where the brook and channels run.
- Founder counts and positions within the habitat rules.
- Starting groundwater.
- How `verify-island` shares code with `verify-seasons`.
- How recordings are kept small.
