# Island water laws: calibration · 18 December 2026

Task 3c of the [island redesign plan](../../plans/2026-12-17-island-redesign.md)
tunes baseflow (soil law 6) and transpiration (vegetation law 5) on the
island and on `seasonlab`. This note starts with what Task 3a measured
before any tuning.

## Seepage faces at the opening (Task 3a)

A scratch test, deleted before the Task 3a commit, read the installed
island's opening state at soil law 6 with `baseflowRate` 4. These are its
figures.

**Who can receive.** 516 of the 15,772 ground patches have at least one
seepage face: 2,142 faces in all.
- Pools: 288 patches, 1,086 faces.
- The sea: 236 patches, 1,056 faces. Eight patches touch both.

**What the receiving water stands on.** At every seepage face, the water
stands on a soil bed with a root zone.
- Pools stand on `pond_bed`: 672 faces at 125 mm deep, 414 at 625 mm.
- The sea stands on `sand` (972 faces) or `marsh` (84), 875 mm deep.

So 672 pool contacts are as shallow as a rain sheet at the minimum
depth. Depth and floor cannot tell a shallow channel from a sheet on the
step below a riser. What separates them is where the water rests: a sheet
rests on ground that was dry at the opening (ruling below).

**Banks above the waterline get nothing.** Scanning down beside each
permeable bed finds water at 3,898 faces. 2,142 of them are the seepage
faces above. The other 1,756 look over a channel or the sea 1 to 12
layers below, with air beside the bed at its own layer. By the spec's
definition these are not seepage faces. Their patches drain only through
the existing seep and the lateral exchange.

**Heads start below the channels.** At the opening, the head lies above
the receiving level for only 10 of the patch-body pairs. In 250 mm bins
from −1,000 mm, the head-minus-level histogram is
`[214 187 102 27 7 1 2 0 0 0 0 0]`. Baseflow therefore starts only as the
water table rises in the wet seasons.

**Open question for Task 3c.** Whether 516 receiving patches can drain the
island is not settled by reading. The first island probe on 20261208
should compare groundwater-to-body plus groundwater-to-sea with candidate
1's seepage onto land, about 3,800 m³ a year.

## Rulings in Task 3a (Claude's call, revised after review)

- **A body that stands on land receives no baseflow** through any face.
  Standing on land means having a cell that was air at the opening and
  rests on a solid cell. A channel widened or deepened into cells dug
  out of its wall is still incised and receives (fixed in `62aa665`;
  before, digging beside a stream cut off its baseflow). This keeps the spec's "baseflow must never
  feed a flood": a sheet on the step below a riser touches the riser's
  beds exactly as a 125 mm channel touches its bank, and a pond spilled
  over its banks keeps touching higher banks below their tops. A lake
  risen inside its banks rests its new cells on its own water and still
  receives. `TestBaseflowNeverFeedsWaterOnLand`.
  - The first version excluded formed bodies (`wb_f…`) by name instead.
    The opus review of b11e288 and 5dca1c0 showed two gaps. An authored
    pond spilled onto flats still received. A stream segment that dried
    or split came back under a formed ID and lost its baseflow for good.
    The body's name now plays no part. `TestBaseflowFollowsTheOpeningWater`.
  - Requiring each face to touch a cell that was water at the opening
    was tried and dropped. A lake that rises a layer drowns its old faces
    and touches new cells, so it would receive nothing exactly when
    groundwater is highest.
- **Frozen pools receive no baseflow.** Their waterline is ice.
  `TestBaseflowFollowsTheOpeningWater`.
- **A sea lying on a bed receives nothing,** as a sheet does. Law 5's
  coastal release checked all six faces of a bed. Law 6 checks side faces
  only, with the level below the bed's top. `TestW3GroundwaterStackedBeds`
  ("sea over upper bed") and `TestBaseflowToTheSea`.

## Rulings in Task 3b (Claude's call)

- **Where transpiration is drawn.** In the soil step's root allocation,
  beside growth uptake (ADR 0016's single writer of root draws), after every
  growth grant in the zone. The soil law stays 6. The plant rule is
  vegetation law 5.
- **Demand.** `transpirationRate` mL a day per canopy cell, where the cells
  form the shading disc (dx² + dz² ≤ r², one cell at radius 0). It is
  scaled by warmth and by the plant's effective light. Warmth uses the
  region's air: none at 0 °C, full at 25 °C. Light is the light growth
  uses, after crowns above. The fractional part carries per plant.
- **Who draws none:** dormant plants (a bare deciduous plant is always
  dormant), withered or unsupported plants, light-independent species
  (fungi have no leaves), and any plant whose zone is frozen.
- **The stop and the order.** Per zone, transpiration shares only the
  water above the zone's stop. The stop is 400‰, raised to the highest
  moisture minimum, over the seed and growing stages, of any plant rooted
  in the zone (dormant or not) and of any seed lot lying on it. The draw
  comes after the soil step's growth uptake and land evaporation. So any
  step in which transpiration drew ends with the zone at or above its
  stop. The next step's opening reading, which `limit` and the lots'
  germination gate use, never finds a plant or a lot short because of
  that draw. A mushroom, at 450‰, shares zones with trees. Unmet demand is
  forfeited, not carried, as saturated uptake is.
  - Growth uptake and evaporation may still take a zone lower in a later
    step, as they did before. A drier zone then reaches a minimum sooner.
    No sink that draws anything can avoid that, so the rule guarantees
    only that the draw itself never takes a zone below a minimum.
  - The first version drew in root allocation, before evaporation, and
    counted plants only. The review showed the same step's evaporation
    then taking a mushroom's zone to 426‰, and tree zones held at 400‰
    keeping mushroom lots, which need 450‰, from germinating.
- **The water leaves the world** through `transpirationMl`, an outflow
  beside `uptakeMl`.

`TestTranspirationKeepsEveryRootedPlantsMinimum` (plants and seed lots,
whole soil steps with evaporation) and `TestTranspirationStopsOnFrozenGround`
were added after the reviews. Each fails without its rule.

## Method (Task 3c)

`worldlab season-probe -case island-seasons -days 180` now writes, twice
a day, the cumulative water budget in litres, the groundwater stock per
region and the share of open beds under at least 125 mm of standing water
(film included, the gate's measure). Each probe of 180 days takes about
55 minutes. The probes run from a pinned tree (`git archive`) of the
commit that built the binary, three gate climates per round. The W2.1
seasons gate is recorded and verified on `seasonlab` alongside each
round.

The constants under calibration:
- `baseflowRate`: mL per hour per seepage face per mm of head above the
  receiving level.
- `transpirationRate`: mL per canopy cell per day.
- `transpirationStopPermille`.
- A rain trim, only if those leave flooding failing.

**Plausibility bound on transpiration.** A canopy cell is a 0.5 m block,
0.25 m². 1,000 mL a day is 4 mm of water a day over the crown in full sun
and warmth, near the top of what real canopies transpire. Before any run,
the canopy cover bounds what transpiration can remove. The island has
about 1,200 plants, most with crowns of 1–49 cells, which cover a small
fraction of its about 39,500 m² of land. At full rate, every crown
together removes roughly a few percent of the year's rain. The spec's 20–35%
target needs either several times that rate or several times the cover.
Round 1 measures it.

## Rounds 1 and 2: three climates, 180 days

Round 1 ran the laws of `5dca1c0` and round 2 those of `2607f61` (no
baseflow onto land, transpiration after evaporation), both with the
starting constants: `baseflowRate` 4, `transpirationRate` 1,000,
`transpirationStopPermille` 400. Climates 20261207, 20261208, 20261211.
Shares are of the year's rain and snow.

| Round 1, year 2 | 20261207 | 20261208 | 20261211 |
| - | - | - | - |
| Rain and snow in | 35,073 m³ | 34,884 m³ | 39,004 m³ |
| Transpiration | 1.5% | 1.5% | 1.4% |
| Soil evaporation | 15.3% | 15.6% | 13.9% |
| Baseflow to bodies and the sea | 0.9% | 0.9% | 0.8% |
| Seepage onto land | 10.3% | 10.4% | 9.8% |
| Flooded share, mean / max | 1.02% / 1.49% | 1.00% / 1.60% | 1.78% / 3.90% |
| Year 3 flooded, mean / max | 1.18% / 1.75% | 1.51% / 2.33% | 11.98% / 23.98% |

- **Transpiration** is about 1.5% in year 2 and 2.2% in year 3: 12–15%
  of summer's rain, about 0.5% of autumn's, none in winter. The 20–35%
  target is out of reach at a plausible rate, as the bound above
  predicted.
- **Baseflow** carries about 340 m³ a year. Seepage onto land stays at
  3,600–3,840 m³, the same as candidate 1's 3,800. The spec's "seepage
  well below today's" is not met.
- **Groundwater** per region in year 3 is within −1% to +5% of year 2.
  Island-wide it holds 54–75% of its capacity (about 13,300 m³ at
  200 mm), so it does not ride the ceiling on average.
- **Flooding fails on all three climates** (item 7: at most 1% on every
  day of years 2 and 3). On 20261211 in year 3 the flooded share climbs
  from 2% to 23% over days 123–131 (snowmelt and about 1,300 m³ of rain a
  day) and holds at 24% from day 156 until the ground freezes. In summer
  it falls below 1% within three days.
- **The flooded beds are formed pools at their minimum depth.** Every
  flooded body at the worst sample sits 125–129 mm deep, on grass,
  forest floor, meadow, gravel, sand and marsh. On 20261211 one sheet
  covers 9,864 beds of the plateau at y 28. Grass takes in 20 mm an hour
  and gravel 90 mm, so the sheets persist because the ground beneath has
  no room, not because it soaks slowly. Beds on stone (226–786 per
  climate) cannot drain into the ground under either law.
- **Round 2** changes little in years 1 and 2: baseflow to bodies rises
  by about 15%, and 20261211's year-2 maximum falls from 3.90% to 1.80%.
  Round 1's year-3 collapse on 20261211 is gone: its year 3 now averages
  1.69% with a 2.62% maximum, so the laws of `5dca1c0` were feeding it.
  Flooding still fails on all three climates in years 2 and 3 (year-3 mean
  1.19%, 1.54%, 1.69%; maximum 1.77%, 2.37%, 2.62%). Regional groundwater
  in year 3 is within −3% to +5% of year 2.

## Screen: one climate, seven variants, 180 days

The screen ran on 20261211 (the wettest of the three) from `62aa665`.
That commit adds the groundwater under each flooded bed to the flood dump:
zone fill, groundwater fill, head above the bed's top, whether and where
the patch seeps, and seepage faces.

Each variant is a scratch tree that changes one line and is never
committed:
- `baseflowRate` ×10 and ×100;
- lateral groundwater conductance ×10;
- `transpirationRate` ×10 (to measure, not to adopt);
- rain ×0.75 and ×0.5 at admission.

A rain trim is a rain-law and contract change, not island data. Rain is
`min(humidity−735, cloud−610)/6` whole mm an hour, with no precipitation
factor.

| Variant | Year 2 flooded, mean / max | Year 3 flooded, mean / max | Beds flooded >15 days (on stone) | Transpiration, yr 3 | Baseflow, yr 3 | Groundwater yr 3 vs yr 2 |
| - | - | - | - | - | - | - |
| base | 1.15% / 1.80% | 1.69% / 2.62% | 3,729 (341) | 2.0% | 1.0% | −3.0% to +0.3% |
| baseflow ×10 | 0.85% / 1.40% | 1.12% / 1.93% | 2,549 (314) | 2.0% | 2.7% | −3.1% to +0.1% |
| baseflow ×100 | 0.78% / 1.19% | 0.95% / 1.75% | 2,345 (333) | 2.0% | 3.4% | −3.1% to +0.1% |
| lateral ×10 | 1.27% / 1.91% | 1.66% / 4.04% | 3,710 (239) | 1.9% | 1.8% | −1.6% to +1.4% |
| transpiration ×10 | 0.85% / 1.59% | 1.03% / 3.94% | 2,406 (245) | 7.7% | 1.0% | −3.9% to −1.1% |
| rain ×0.75 | 1.02% / 1.55% | 0.97% / 1.40% | 2,755 (366) | 2.3% | 1.2% | −2.6% to +1.4% |
| rain ×0.5 | 0.34% / 0.49% | 0.41% / 0.62% | 1,003 (196) | 2.5% | 1.3% | −2.7% to +4.6% |

Item 7 needs at most 1% on every day of years 2 and 3 **and** no bed
flooded for more than 15 days in a row.
- Only rain ×0.5 meets the 1% limit.
- No variant meets the 15-day rule.

**Counted beds and window.** The probe counts the top support of every
opening land column that drains to the sea without climbing. On this
island, which has no traps, that is the gate's counted ground. Its long
runs count from day 0, so year 1 is included. Clipping each bed's longest
run to days 60–180 gives a lower bound for the gate's window:

| | base | baseflow ×10 | ×100 | lateral ×10 | transpiration ×10 | rain ×0.75 | rain ×0.5 |
| - | - | - | - | - | - | - | - |
| Beds >15 days, whole run | 3,729 | 2,549 | 2,345 | 3,710 | 2,406 | 2,755 | 1,003 |
| Beds >15 days in days 60–180 (at least) | 3,492 | 2,213 | 1,858 | 3,258 | 1,982 | 2,653 | 965 |

The longest run is 177 days in the base variant and 139 days under rain
×0.5. The probe's measure was imported from the spike and has not been
cross-checked against `verify-island`.

**What the persistent floods are.** At each variant's worst sample, every
bed flooded for more than 15 days lies under a formed pool 125–130 mm
deep. That is a single-layer sheet at the minimum depth. None is a deep
hollow.
- In the base variant these are 99 sheets of up to 198 beds.
- They lie on the quarry floor (gravel and stone at y 28), coastal sand
  and dunes at y 16–20, meadows, grass and forest floor.

**Pinned at a lip, not ponded on a flat.** The opening heights classify
each such sheet's edge (scratch test on the pinned tree, never
committed).
- In the base variant, 98 of the 99 sheets have a lower column or an
  installed body beside their edge. Such a sheet stands at its spill level
  and pours anything above it. Only one sheet, holding one window bed,
  has nothing but level or higher ground around it.
- The other variants split the same way: rain ×0.5 has 32 such sheets and
  2 on a flat (872 and 10 window beds).
- Along its flat, the step down nearest a window bed is 0–3 columns away
  for 1,903 of the base variant's 3,492 window beds. It is 4–7 columns
  away for 1,219, and more than 12 columns (6 m, the spec's rule) for
  only 12.
- Terrain under the spec's terrace rule therefore cannot remove them. The
  exceptions are the quarry floor's stone (17 beds flooded for 150 days
  or more, at x 220–225, z 92–107) and those few wide spots.

**When.**
- Long runs start in late summer and autumn: 3,171 of 3,729 start in days
  25–44 of a year (784 of 1,003 under rain ×0.5).
- They end in spring after the thaw, or are still running when the probe
  ends in year 3's winter (1,792).
- Flooding is lowest in summer (mean 0.55–0.66%) and highest in winter and
  the following spring (1.7–2.3%).
- Base variant, year 2 into year 3:
  - Day 95 (autumn, ground unfrozen): 1,857 flooded beds.
  - From day 105 the ground freezes.
  - Day 110: 2,787 flooded beds, soil 100% frozen, sheets frozen.
  - Day 122: the peak of 4,005, as snowmelt lands on ground still 99.9%
    frozen.
  - Day 130: 1,797, after the thaw.
- The frozen spell, about days 105–125, lasts about 20 days. That alone is
  longer than the 15-day limit, so any sheet standing when the ground
  freezes fails it.

**Why the sheets stand.**
- A sheet at the minimum depth cannot pour. Its spill level is its lowest
  lip's layer bottom plus `spillHeadMm`, which equals `minDepthMm`, and
  the manifest contract requires `spillHeadMm ≥ minDepthMm`.
- The flood dump (day 123, at the thaw peak, ground frozen) shows the soil
  zone full under 3,053 of the 3,664 flooded soil beds, and the
  groundwater head at or above the bed's top under 2,802. That reading
  comes from frozen ground and says nothing about autumn. The dump only
  records the worst sample.
- Open water evaporates at
  `min(600, temp+100) × (1000−humidity) × 4(500+light) / 4×10⁶` mL per
  column-hour (temperature in tenths of a degree). A rough estimate from
  that formula: 6–10 mm a day in summer, about 3 mm a day in a wet
  autumn, and nothing once the pool freezes.
- Autumn rain (the year averages about 15 mm a day) keeps a pinned sheet
  topped up at its spill level until the ground freezes.
- Less water shrinks the area a lot: rain ×0.5 removes about 72% of the
  window beds and baseflow ×100 about 47%. But a sheet that forms in
  autumn and is pinned at a lip stands until the thaw in every variant.

**Conclusion.** No screened calibration of baseflow, transpiration or rain
(down to one half) passes item 7's 15-day rule. The long runs are sheets
pinned at their spill level through the frozen spell. This goes to Jérôme
before any gate candidate is spent (see the decision note in the ledger).

## Three more screens: levers combined, and a sheet-drain prototype

Same climate (20261211), same 180 days, same scratch-tree method, from
`62aa665`. None of these trees is committed.
- **Baseflow ×100 + rain ×0.75**: a calibration that could be adopted.
- **Baseflow ×100 + transpiration ×10 + rain ×0.5**: every lever at its
  strongest screened value, as a bound.
- **Sheet drain (prototype law change)**: a formed body in a single layer
  pours everything above its lowest lip's layer bottom. Its spill head is
  0 instead of 125 mm, in both `spillLevel` and the pass's pour share.
  Every other body, installed or deeper than one layer, keeps the 125 mm
  head. Rain is unchanged.

| Variant | Year 2 flooded, mean / max | Year 3 flooded, mean / max | Beds >15 days, whole run (on stone) | Beds >15 days in days 60–180 (at least) | Sheets holding them: at a lip / on a flat |
| - | - | - | - | - | - |
| base | 1.15% / 1.80% | 1.69% / 2.62% | 3,729 (341) | 3,492 | 98 / 1 |
| rain ×0.5 | 0.34% / 0.49% | 0.41% / 0.62% | 1,003 (196) | 965 | 32 / 2 |
| baseflow ×100 + rain ×0.75 | 0.48% / 0.88% | 0.68% / 1.12% | 1,633 (211) | 1,334 | 55 / 1 |
| all three levers | 0.18% / 0.37% | 0.28% / 0.99% | 733 (181) | 448 | 19 / 2 |
| sheet drain, full rain | 0.08% / 0.20% | 0.08% / 0.21% | 236 (40) | 162 | 0 / 13 |

The last column counts sheets at each variant's worst flood dump (day
123, or day 164 for the sheet drain).

**Calibration alone does not pass.** Even with every lever at its
strongest, 448 beds stay flooded for more than 15 days in the window, and
year 3 peaks at 0.99%. Baseflow ×100 + rain ×0.75 fails both parts of item
7.

**The sheet drain removes the pinned sheets.**
- At full rain it cuts the window's long-flooded beds from 3,492 to 162
  (−95%). Flooding never passes 0.21% of counted ground.
- No remaining sheet sits at a lip. All 13 at its worst dump stand on a
  flat, with nothing but level or higher ground around them. Every one of
  their window beds is 0–11 columns from a step down.
- The longest run is 39.5 days. 212 of the 236 long runs start in autumn
  and stand through the frozen spell, as in the base variant.
- Located on 16-column tiles: 81 window beds lie at y 28–31 in x 208–271,
  z 80–159, on gravel and stone at the quarry. This uses a slightly wider
  clip that counts 165. The rest are a few flats of forest floor, grass and
  path at y 18–25.

**What the sheet drain keeps.**
- The named bodies. The same 29 (lake, pond, brooks, creeks, rills, rims,
  river and inlet) appear in both runs' frozen-pool lists. The lists differ
  only in when two bodies freeze: `wb_brook_05` in year 2 freezes only in
  the base variant and `wb_creek_09` in year 3 only under the sheet drain.
  That shows the bodies are there, not that their levels match; item 8
  needs `verify-island`.
- Water stored in finite bodies stays near the opening's 774 m³: 737–790
  m³ through day 180. In the base variant it climbs to 925 m³ as sheets
  accumulate.
- Water leaves instead of standing. By day 140, 203 m³ more has reached
  the sea than in the base variant, and 240 m³ less has evaporated from
  open water.
- Perennials are as in the base variant. On day 179, pines number 2,151
  against 2,147 and perennials 9,415 against 9,235. Rain ×0.5 leaves 570
  pines, and all three levers together leave 404.
- Annuals are mixed (single samples on day 140, sheet drain against base):
  - fewer: wheat 19 against 32, mushrooms 37 against 59, carrots 18
    against 22, ready seed lots 460 against 491;
  - more: flax 30 against 27, herbs 35 against 23.
- The run took 5,243 s wall time against 6,324 s for the base variant.

**Not yet checked for the sheet drain.**
- The prototype keys on formed IDs. A split part of an installed body (W6)
  or a refilled stream segment in a single layer would also lose its head.
  The real rule must decide those cases.
- Body churn. By day 115 the newest formed ID is `wb_f010296`, against
  `wb_f000592` in the base variant: about 17 times as many bodies formed.
  Not measured: the flow-event volume, and ID growth in a durable world.
- Not run on it: `verify-island`, the W2.1 recordings, the hydrology pins,
  `make test`, or any other climate.
- A liquids law change is liquids 9 → 10, with an ADR. The manifest
  contract's `spillHeadMm ≥ minDepthMm` stays for installed bodies.

**The flats that remain.**
- Every one of the 13 sheets lies against a step up one block high, along
  the foot of a terrace riser. Its other edges are level dry ground; none
  touches lower ground or water.
- The same beds, not the same sheets. 152 of the 162 window beds were
  also flooded for more than 15 days in the base variant, 131 of them
  inside the window. But at the base variant's worst dump (day 123), 145
  of the 162 lay under 12 sheets that touched a step down and were held by
  the spill head, and 17 were dry. The sheet drain empties those sheets;
  under it, a sheet with no lip floods the same beds.
- Six sheets (70 window beds) lie in the quarry tiles, on gravel, stone and
  forest floor. The rest lie on forest floor and path at y 25 (one sheet,
  23 beds), and on grass and clay at y 18–23.
- A sheet at the minimum depth reaches the step down only if more water
  spreads it there. Until then it waits for evaporation, and from autumn
  the ground freezes first.
- Whether terrain can remove these is unmeasured. They already meet the
  spec's 6 m rule: each lies 0–11 columns from a step down.

**If frozen days did not count.** Item 7 counts every day. This is a
measurement for Jérôme, not a proposal to loosen it.
- Each bed's longest run is clipped to days 60–180. Days on which at least
  half the island's soil is frozen are then removed: days 60–65, 105–126
  and 165–180 in this run.
- Under the sheet drain, 3 beds still exceed 15 days. They are all in one
  grass sheet at x 404–405, z 272–273, y 22, at 15.3–19.3 unfrozen days.
  If a frozen spell instead ends a run, 1 bed still exceeds 15 days.
- Without the sheet drain: base 1,920, all three levers 164, rain ×0.5 498.
- These are lower bounds. The probe keeps only each bed's longest run, and
  "frozen" here is island-wide, not per bed.

**Conclusion.**
- Item 7's 15-day rule fails on the spill rule for sheets, which
  calibration does not reach: every lever at its strongest still leaves
  448 beds.
- The sheet drain is necessary but not sufficient. It removes the pinned
  sheets at full rain and leaves the perennials as they were. On this one
  climate, at least 162 beds in 13 flat sheets at the foot of terrace
  risers still flood for more than 15 days, the longest for 39.5.
- Nothing measured yet shows what clears those flats:
  - terrain is unmeasured;
  - excluding frozen days leaves at least 3 failing beds;
  - the sheet drain combined with a calibration lever has not been run.
- All of this is Jérôme's to decide before any gate candidate is spent.

## The sheet drain with baseflow ×100, and what holds the flats

Jérôme chose option A on 18 December: the sheet drain becomes liquids law
10, and scratch screens come before choosing what clears the flats. This
screen is the prototype (`s0`, formed IDs) with baseflow ×100, on climate
20261211, 180 days, from `62aa665` (scratch tree, not committed).

| Variant | Year 2 flooded, mean / max | Year 3 flooded, mean / max | Beds >15 days, whole run (on stone) | Beds >15 days in days 60–180 (at least) | Sheets holding them (worst dump) |
| - | - | - | - | - | - |
| sheet drain | 0.08% / 0.20% | 0.08% / 0.21% | 236 (40) | 162 | 13 on flats, 117 beds (day 164) |
| sheet drain + baseflow ×100 | 0.07% / 0.22% | 0.08% / 0.21% | 167 (29) | 104 | 13 on flats, 80 beds (day 105) |

**Baseflow ×100 does not clear the flats.** It removes 58 of the 162
window beds and leaves 104. Baseflow to bodies rises from 0.5% to 1.4% of
rain and to the sea from 0.2% to 0.7–0.8%; groundwater in year 3 against
year 2 moves as without it (−2.2%, −3.1%, −2.1%, +0.1% by region).

**What the remaining sheets are** (the 15 formed bodies holding window
beds at the day-105 dump):
- One layer deep, 125–155 mm (two single cells at 176 and 244 mm), 1 to 34
  cells.
- Each touches higher ground on 1 to 17 of its edge faces, the foot of a
  terrace riser, and level dry ground on the rest. None touches lower
  ground or water, so none has a lip.
- The flat's nearest step down or opening water is 2 to 8 columns away
  along the same level.
- The ground beneath is saturated: soil zones at 997–1000‰ and groundwater
  at 992–999‰ of capacity under 12 of them, with the patch's head 23–599 mm
  above the bed top. Rain on them and on the riser above cannot soak in.
- Seepage lands on only one of them: the patches' seep outlets lie
  elsewhere. Two sheets stand on quarry stone with no ground beneath.

**Why a sheet stays: a hypothesis, being traced.** The code allows two
ways for a lipless sheet to form at a riser's foot, and the sheets' shape
cannot tell them apart:
- **Runoff.** Film on a terrace moves to the lowest receiver beside it: at
  the foot of a riser, the lower flat's bed or a sheet standing on it.
  Film routed to a bare bed is routed again and reaches the lower flat's
  step down (`moveFilm`). Film routed into a sheet joins the body and is
  never routed again.
- **A pour landing.** A lip's pour onto dry ground forms a new body at the
  landing cell from any share, with no minimum-depth test (the liquid
  pass's pour, I8). Under the sheet drain a terrace's sheet pours off its
  lip and can land at the foot of the riser below.

Either way, a sheet spreads only where it keeps 125 mm in each cell, so it
reaches the step down 2–8 columns away only if enough water arrives.
Neither the feed nor evaporation has been measured. A scratch trace tags
each formed body's origin (film promotion, pour landing or split).

## The rule as built on three climates, and where the flats' sheets come from

**Liquids law 10 as built** (`e8da50f`: a land sheet is a finite body
in one layer of cells that were air at the opening). These are scratch
screens of the same rule without the version bump, 180 days each:

| Climate | Year 2 flooded, mean / max | Year 3 flooded, mean / max | Beds >15 days, whole run (on stone) | Beds >15 days in days 60–180 (at least) | Sheets holding them (worst dump) |
| - | - | - | - | - | - |
| 20261211 | 0.07% / 0.21% | 0.07% / 0.20% | 214 (33) | 141 | 11 on flats, 100 beds (day 105) |
| 20261207 | 0.06% / 0.20% | 0.07% / 0.20% | 157 (21) | 118 | 8 on flats, 41 beds (day 156) |
| 20261208 | 0.06% / 0.17% | 0.07% / 0.19% | 208 (25) | 120 | 8 on flats, 48 beds (day 45) |

Base variants on the same climates: at least 3,492, 2,245 and 2,991 window
beds, nearly all under sheets at a drop. On 20261211 the rule's results
differ from the prototype's from day 2, by a litre or two of stored
water.
- The daily 1% limit holds on every climate; the 15-day rule fails on
  every one, through lipless sheets on flats.
- The W2.1 seasons gate under the rule (`vegetation -case seasons`, then
  `verify-seasons`, on 20261207, 20261208 and 20261211): 10 of 10 criteria
  on each.

**Where the sheets come from.** A scratch copy tags every formed body
with the call that made it: promotion of film, a pour landing on dry
ground, or a split (20261211, 110 days).
- Of 362 formed bodies seen at samples, 185 began as film and 170 as a
  land sheet's pour landing. Pour-landed bodies are short-lived: 8 lived
  more than 15 days, against 22 from film.
- All 6 formed bodies holding long-flooded beds at the day-105 dump began
  as film, between days 88 and 104.
- A second scratch copy logs every runoff walk that leaves at least 32 L
  of film on one bed (enough for a pool), island-wide for 45 days. All 784
  such offers, and all 769 pools formed from film, came from one case: a
  walk with an outlet that took in a lower bed, one layer below its
  level, already holding a full layer of film (125 L). No pool formed
  from a walk without an outlet.

**The mechanism.** The runoff walk counts "an already-filled lower column"
as part of the flat (`startSurface`). It leaves such a column its full
layer of film, and `finishFilm` offers that film as a pool. On the
island these columns are not hollows: they are the first bed of the
terrace below a riser, which collects the upper terrace's runoff faster
than its own walk routes it on.
- Example: bed (226, 28, 92) in the quarry, below the riser of the
  y 29 terrace. The walk at level 29 explores 153 beds and finds an outlet
  beside it at (227, 28, 92), yet the bed keeps 125 L, which forms a pool
  of 125 L. This repeated five times in 5 days.
- The pool then spreads along the riser's foot, 125 mm deep where it can,
  as a sheet with no lip. Its own terrace's step down, 2–6 columns away,
  is never reached.

This is the runoff router (the soil law's fields), not the sheet drain.
A scratch fix is being screened: such a column keeps its film without a
pool offer and is routed again by its own walk, which drains it to its
own outlet or, in a real hollow, offers the pool itself. A real hollow's
existing offer keeps its amount and age.

## The router fix, screened on three climates

**The scratch fix** (`s3`: law 10 as built plus one change in
`finishFilm`). When a walk with an outlet finishes a lower column it took
in full, the column keeps its film, the walk offers no pool for it, and
the column is queued for its own walk. An offer the column already holds,
a real hollow's, keeps its amount and age. In a scratch tree it fails the
same five water tests as law 10 alone (the floating-bed W3 fixtures and
the breach waterfall pins), and no others. `TestW3RunoffWaitingAge` failed
on a first draft that deleted such offers; the version screened keeps
them.

| Climate | Year 2 flooded, max | Year 3 flooded, max | Beds >15 days, whole run | Beds >15 days in days 60–180 | Worst sample |
| - | - | - | - | - | - |
| 20261211 | 0.00% | 0.00% | 0 | 0 | 2 beds, day 41 |
| 20261207 | 0.00% | 0.00% | 0 | 0 | 2 beds, day 102 |
| 20261208 | 0.00% | 0.00% | 0 | 0 | 2 beds, day 5 |

Against law 10 alone, on day 179:

| Climate | Water in finite bodies (m³) | Soil, groundwater | Perennials | Pines |
| - | - | - | - | - |
| 20261211 | 783 against 800 | within 0.1% | 9,394 against 9,355 | 2,180 against 2,141 |
| 20261207 | 787 against 793 | within 0.1% | 9,203 against 9,209 | 2,066 against 2,080 |
| 20261208 | 783 against 802 | within 0.2% | 8,886 against 8,970 | 2,161 against 2,256 |

- On 20261211, annuals on day 140 are close to law 10 alone (wheat 22
  against 20, mushrooms 47 against 35, ready seed lots 497 against 492).
  The frozen named bodies are the same list.
- Formed bodies: by day 179 the newest ID is `wb_f000110`, against
  `wb_f009330` for law 10 alone, so about 85 times fewer bodies form.
- Gross runoff moved by the router rises about 4%. Baseflow to bodies,
  summed over the run to day 180, falls from 810 to 664 m³ on 20261211
  (18%), from 774 to 741 m³ on 20261207 (4%) and from 811 to 667 m³ on
  20261208 (18%). (An earlier version of this line gave 0.81 and 0.66 m³:
  a unit slip.)
- The run took 5,195 s against 5,830 s.

**Not run on the fix:** the W2.1 recordings, `verify-island`, `make test`
or the other two gate climates. Whether law 10 is still needed is the
next section.

## The router fix without law 10

**The scratch fix alone** (`r`: the base variant, liquids law 9, plus the
same change in `finishFilm`), 180 days each:

| Climate | Year 2 flooded, max | Year 3 flooded, max | Beds >15 days, whole run (on stone) | Beds >15 days in days 60–180 (at least) | Sheets holding them (worst dump) |
| - | - | - | - | - | - |
| 20261211 | 0.17% | 0.23% | 82 (0) | 82 | 2 at a drop, 82 beds (day 122) |
| 20261207 | 0.10% | 0.14% | 141 (0) | 141 | 2 at a drop, 141 beds (day 125) |
| 20261208 | 0.03% | 0.10% | 141 (8) | 141 | 3 at a drop, 141 beds (day 124) |

**Where they are.** On every climate two of the sheets lie on one sand
terrace at y 16 (their beds fall within x 259–287, z 422–440 on all
three), between two streams two blocks lower and above a third along
z 444. On 20261208 a third sheet lies at
y 22 (x 454–465, z 146–153, grass and stone, 40 beds). Each is a formed
pool 125 mm deep with a step down at its edge: law 9's spill head holds
it, and law 10 drains it (law 10 with the fix leaves none). This scratch
copy tags no origins, so how these pools formed is not known.

Against law 10 with the router fix, on the last sample (day 180):

| Climate | Water in finite bodies (m³) | Soil, groundwater | Perennials | Pines |
| - | - | - | - | - |
| 20261211 | 790 against 783 | the same to 1 m³ | 9,447 against 9,394 | 2,190 against 2,180 |
| 20261207 | 792 against 787 | the same to 1 m³ | 9,163 against 9,199 | 2,066 against 2,066 |
| 20261208 | 788 against 783 | the same to 1 m³ | 8,953 against 8,886 | 2,193 against 2,161 |

Runoff matches law 10 with the fix within 0.1%, baseflow to bodies
within 0.5%.

Law 10 with the router fix against the base variant (law 9, no fix), on
the last sample (day 180):

| Climate | Water in finite bodies (m³, opening 774) | Baseflow to bodies, run total (m³) | Perennials | Pines |
| - | - | - | - | - |
| 20261211 | 783 against 906 | 664 against 847 | 9,394 against 9,233 | 2,180 against 2,146 |
| 20261207 | 787 against 875 | 741 against 819 | 9,199 against 9,214 | 2,066 against 2,167 |
| 20261208 | 783 against 907 | 667 against 856 | 8,886 against 8,932 | 2,161 against 2,263 |

Soil and groundwater stay within 0.2% of the base variant. Pines fall
about 5% on 20261207 and 20261208 and rise 2% on 20261211.

**What this answers.** Each change fails the 15-day rule on its own, on
all three climates: law 10 alone through sheets on flats (118–141 window
beds), the router fix alone through sheets at a drop (82–141). Together
they pass on all three. Both are needed.

## Both changes on the other gate climates, and the seasons gate

Law 10 with the router fix (`s3`), scratch screens of 180 days on the
two remaining gate climates:

| Climate | Year 2 flooded, max | Year 3 flooded, max | Beds >15 days, whole run | Water in finite bodies, day 180 (m³) | Perennials | Pines |
| - | - | - | - | - | - | - |
| 20261219 | 0.00% | 0.00% | 0 | 787 | 9,690 | 1,500 |
| 20261220 | 0.00% | 0.00% | 0 | 783 | 9,346 | 2,093 |

Pines on 20261219 stand well below the other four climates (2,066–2,180),
and the base variant there ends lower still, so the climate holds them
down, not the change. The base variant on the same climates, day 180:

| Climate | Base year 3 flooded, max | Base beds >15 days, whole run | Water in finite bodies (m³) | Perennials | Pines |
| - | - | - | - | - | - |
| 20261219 | 2.28% | 3,140 | 891 | 9,559 (both changes 9,690) | 1,441 (both changes 1,500) |
| 20261220 | 2.43% | 4,153 | 905 | 9,199 (both changes 9,346) | 2,133 (both changes 2,093) |

**The W2.1 seasons gate** under the same scratch binary
(`vegetation -case seasons`, then `verify-seasons`) on 20261207, 20261208
and 20261211: record and verify exit 0, 180 days replayed and matched,
10 of 10 criteria on each.


## The committed fix (`c9fd89f`) against the screens

- **Same run.** `worldlab` built at `c9fd89f`, `season-probe` on 20261211
  for 10 days: all 20 rows equal the first 20 of the `s3` screen. The
  world code differs from the scratch copy only in comments, the liquids
  version number and the scratch origin tags.
- **The router queue stays far below its checkpoint limit.** The fix can
  queue a column twice. A scratch copy of `s3` that logs the queue
  (20261211, 180 days; its rows equal the `s3` screen's): at most 160,639
  entries against the checkpoint limit of 41,951,232, and no column queued
  twice at any soil step. Duplicates inside a step are not counted; each
  needs one router visit, so they are bounded by the visit budget.
- **The breach re-pins are law 10's.** With the router fix switched off,
  `TestBreachOpensAWaterfall`, `TestBreachScriptCompletes` and
  `TestBreachRestartMidDrain` pass on the re-pinned values.
- **Other gate items on the `s3` screens** (five climates, from the probe
  rows, not a gate run):
  - every species keeps living plants or seeds on every daily sample, and
    every perennial species has living plants at the end of days 59, 119
    and 179;
  - the annuals and the mushroom have none then, as they overwinter as
    seed: item 3's wording question;
  - groundwater per region, year 3 mean against year 2: within ±5.1%.

## The W2.1 seasons gate from the committed code

`vegetation -case seasons`, then `verify-seasons`, with `worldlab` built
at `c9fd89f` (law 10 and the router fix):

| Seed | Criteria | Finite water, day 179 against day 119 | Year-3 mean against year 2 |
| - | - | - | - |
| 20261207 | 10 of 10 | −1.3% | +0.2% |
| 20261208 | 10 of 10 | −3.7% | +0.3% |
| 20261211 | 10 of 10 | −0.6% | +0.2% |
| 20261219 | 9 of 10 | +19.4% (4.02 → 4.80 m³) | +0.5% |
| 20261220 | 10 of 10 | +2.9% | +0.5% |
| 20261231 (held out) | 9 of 10 | +21.1% (3.72 → 4.50 m³) | −0.3% |

`verify-seasons` exits 1 on 20261219 and on the held-out 20261231. On
both, water is the only failing criterion: year-3 stocks within ±10% of
year 2, which `verify-seasons` reads as the stocks at the end of days 119
and 179 (the last day of each year's winter). Year means come from the
recording's `budgets.csv` (every sample, days 60–119 and 120–179).

**What is established.**
- Law 10 is the trigger. On 20261219 the base variant and the router fix
  alone both end both years at 9,032,000 mL (0.0%). The W2.1 release
  reports finite water at 0.0% on all six seeds: the lab's pools were
  sheets standing at the 125 mm head, full on every winter's last day, so
  the check compared a ceiling with itself.
- Under law 10 they drain to their lips. The stock falls to about 4.3 m³
  and ranges from about 4.0 to 4.6 m³ within a year, while the year
  means agree within 0.5% on every seed.
- Under law 9 the year means drifted while the single days matched: the
  base variant's year-3 mean is 7.7% below year 2 on 20261219, and an
  earlier law-9 recording at round-3 constants is 11.2% above on 20261207.

**Not established:** why 20261219 and 20261231 swing about 20% between
the two days while the other seeds stay within 4%. It is not
end-of-winter snow (20261207: snow +26.5%, finite −1.3%; 20261231: snow
−16.5%, finite +21.1%), nor rain or melt in each year's last five days
(20261211 takes 11.1 m³ of rain in days 175–179 and its finite water
falls 0.6%).

## The W2.1 gate under the year-mean check (19 Dec)

**Decided by Jérôme (19 Dec): option A.** `verify-seasons` judges finite
water on year means: the mean of year 3's 60 day-end stocks within ±10%
of year 2's (`73bf6c6`). Soil water, groundwater and snow keep their
checks; day 179 against day 119 is reported as `finiteMlEndOfYear`.

The six recordings above were verified again with `worldlab` built at
`73bf6c6`, from a tree pinned there (`git archive`). The kernel is
unchanged since `c9fd89f`, so the recordings stand; the old verify
folders were kept as `seasons-verify-day179`.

| Seed | Exit | Criteria | Finite water, year means (days 120–179 against 60–119) | Day 179 against day 119, reported |
| - | - | - | - | - |
| 20261207 | 0 | 10 of 10 | 4.32 against 4.28 m³, +1.1% | −1.3% |
| 20261208 | 0 | 10 of 10 | 4.21 against 4.34 m³, −2.9% | −3.7% |
| 20261211 | 0 | 10 of 10 | 4.34 against 4.28 m³, +1.4% | −0.6% |
| 20261219 | 0 | 10 of 10 | 4.28 against 4.20 m³, +1.8% | +19.4% |
| 20261220 | 0 | 10 of 10 | 4.38 against 4.29 m³, +2.1% | +2.9% |
| 20261231 (held out) | 0 | 10 of 10 | 4.24 against 4.27 m³, −0.9% | +21.1% |

- The verifier's year means use one stock per day, the day's end. They
  differ from the `budgets.csv` means above, which use every sample
  (±0.5%): −2.9% to +2.1%, well inside ±10%.
- The held-out seed had already failed under the old check when this one
  was chosen, so its pass here confirms nothing new.
- The year-mean check also sees what the old one could not: the law-9
  drifts above (−7.7%, +11.2%) were invisible at the end of winter.
- Soil water (−0.6% to +0.5%) and groundwater (−0.1% to +0.2%) are
  unchanged from the earlier verification.

This closes Task 3c. Baseflow and transpiration keep the constants set
in Tasks 3a and 3b (`baseflowRate` 4 mL/h per mm of head,
`transpirationRate` 1,000 mL a day per canopy cell, stop at 400‰), with
the law fixes made after review (`2607f61`, `62aa665`). No rain factor is
applied. The two law changes the calibration found necessary, liquids law
10 and the router fix in soil law 6, are committed. Transpiration measures a few percent of rain and snow, the
target as amended (Decided by Jérôme, 19 Dec).
