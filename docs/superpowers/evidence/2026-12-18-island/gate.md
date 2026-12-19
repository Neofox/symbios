# Island gate: candidate 3 · 19 December 2026

Task 5 of the [island redesign plan](../../plans/2026-12-17-island-redesign.md)
records the installed island for 180 days on the five gate climates and
judges each with `worldlab verify-island`
([spec, "The gate"](../../specs/2026-12-17-island-redesign-design.md)).
This is candidate 3. Candidates 1 and 2b were spent under the old laws, so
after this one, one candidate remains.

**Result: the island passes on all five climates.** `verify-island`
exits 0 on each: 8 of 8 criteria, and the repeat of 20261207 matches on
every checkpoint. One reported W2.1 row fails everywhere. On 19 December
Jérôme ruled that item 2 gates only temperature and precipitation and
reports drying (option A, after the breakdown below):

- **Summer drying fails in every region of every climate.** Over summer
  days 15–29 of years 2 and 3, 14.9–19.4% of open bed-days sit below 200‰ at
  12:00. W2.1 requires under 5%. Only this half of the row fails: at least
  78.3% of bed-days sit in 200–900‰, where W2.1 asks 60%.
- `verify-island` gates only W2.1's temperature and precipitation rows.
  It reports snow, ice, frozen ground and drying. That was Claude's ruling
  in Task 2 (`52af2d6`), before any candidate ran: those rows were tuned on
  `seasonlab`'s open meadow and pond. Snow, ice and frozen ground pass on all
  five climates, so drying is the only reported row that fails.
- Item 2 says "the W2.1 check table holds per region", and that table
  ([ADR 0022](../../../adr/0022-four-seasons.md)) contains all six rows. Read
  that way, item 2 fails on all five climates.
- Drying already failed on candidate 1, under the old laws, at 13.6–15.6%,
  and was not raised then. What moved it to 14.9–19.4% is not measured;
  candidate 1's recordings have since been deleted.
- Nothing was re-gated or tuned. Jérôme approved the gate's criteria
  with the look and the merge on 19 December.

## What ran

From commit `82f0cff` (law set: weather 2, rain 3, soil 6, liquids 10,
vegetation 5), pinned as a `git archive` tree:

```
go build -o bin/worldlab-82f0cff ./cmd/worldlab     # sha256 e173cafd42c998bf…
worldlab vegetation -case island -seed <climate> -out c3-<climate>     # five climates, and 20261207 again as c3-20261207r
worldlab verify-island -out c3-<climate>                                # 20261208, 20261211, 20261219, 20261220
worldlab verify-island -out c3-20261207 -repeat c3-20261207r
python3 -I gate_margins.py c3-<climate>...                              # the margins below
```

- All six recordings ran at once: 3,329–3,368 s each, at most 576 MB
  resident, 755–783 MB on disk (the spec allows 3 GB).
- *Note, 20 December 2026:* after Jérôme's approval, every recording
  here except `~/symbios-lab/island/c3-20261207`, which the review
  record's "watch a year" uses, was deleted to free disk space, with the
  held-out `c3-20261231`. The commands above regenerate them from
  `82f0cff`, about an hour each; the drying scripts in `testdata/` need
  them back first.
- The five checks ran at once and took about an hour.
- Since `82f0cff` the branch has changed only Go comments, the viewer's
  falls (`apps/web`) and one spec line. A later change under
  `internal/world`, `cmd/worldlab`, `worlds/` or the terrain source voids
  this result.

| Climate | Final hash | Days replayed |
| - | - | - |
| 20261207 | `696db2770c76d8a9…` | 180, and all 181 checkpoints equal the repeat |
| 20261208 | `19038bdc46c9626b…` | 180 |
| 20261211 | `32713b6b68ada8fa…` | 180 |
| 20261219 | `971fd1dc4c13dd9c…` | 180 |
| 20261220 | `024a2f457905a7a2…` | 180 |

The last checkpoint, day 180, has nothing after it to replay to.

## Margins

The thinnest value of each gated measure, from
[`gate_margins.py`](gate_margins.py) over the CSVs `verify-island` wrote.

| Criterion | Limit | 20261207 | 20261208 | 20261211 | 20261219 | 20261220 |
| - | - | - | - | - | - | - |
| 1 Build: trapped columns and pools | 0 | 0 | 0 | 0 | 0 | 0 |
| 2 Temperature and precipitation rows failing | 0 | 0 | 0 | 0 | 0 | 0 |
| 3 Fewest living plus seeds on a daily sample | > 0 | 6 (oak, the opening) | 6 | 6 | 6 | 6 |
| 3 Fewest living perennials at a year's end | > 0 | 13 (oak, day 59) | 14 | 17 | 11 | 16 |
| 4 Fewest spring germinations, years 2–3 | > 0 | 31 carrot | 32 flax | 31 carrot | 25 carrot | 23 carrot |
| 4 Fewest soil steps with a fruiting plant | > 0 | 412 carrot | 1,286 plum | 1,044 carrot | 968 carrot | 1,443 carrot |
| 5 Gated winter deaths | 0 | 0 | 0 | 0 | 0 | 0 |
| 6 Lowest perennial adults, day 179 ÷ day 119 | ≥ 0.5 | 0.84 berry | **0.73** berry | 0.80 berry | 0.89 berry | 0.89 berry |
| 6 Shortest spread of a spring's germinations | ≥ 30 m | 95.4 m | 95.3 m | 94.4 m | 94.8 m | 94.5 m |
| 7 Most flooded beds on a sample, of 157,512 | ≤ 1% | 2 | 2 | 2 | 2 | 1 |
| 7 Longest flooded run (samples, four a day) | ≤ 15 days | 4 | 3 | 4 | 3 | 4 |
| 8 Soil water per region, year means | ±10% | +4.3% SW | **+9.0% NW** | **−7.5% SW** | **−7.8% SW** | +6.2% SE |
| 8 Groundwater per region, year means | ±10% | +3.3% SW | +5.0% NW | −3.4% NE | −3.6% SW | +5.1% SE |
| 8 Soil nutrients | ±10% | −0.6% | −0.6% | −0.5% | −0.6% | −0.7% |
| 8 Pond, lake and sea levels, year means | ±50 mm | +0 | +0 | +0 | +0 | +0 |
| 9 Repeat | every checkpoint | 181 of 181 | | | | |

Reported, not gated:

| Row | 20261207 | 20261208 | 20261211 | 20261219 | 20261220 |
| - | - | - | - | - | - |
| Summer drying: worst region below 200‰ (W2.1: under 5%) | 19.4% NE | 19.1% SW | 17.0% NE | 14.9% NW | 17.4% NE |
| Snow, ice, frozen ground | pass | pass | pass | pass | pass |
| Annual cold deaths, years 1/2/3 | 64/114/63 | 90/117/68 | 91/74/46 | 105/99/57 | 15/50/50 |
| Mushroom cold deaths, years 1/2/3 | 12/21/5 | 7/18/17 | 10/10/12 | 19/11/29 | 5/2/7 |
| Awake perennial sprouts starved outside winter, years 1/2/3 | 7/71/273 | 10/111/294 | 16/92/324 | 19/95/270 | 15/81/283 |

## Thinnest points

1. **Soil water per region** is the closest gated measure: +9.0% in the
   northwest on 20261208, and −7.8% and −7.5% in the southwest on 20261219
   and 20261211. Candidate 1 failed this item at +11.7% in the northwest
   while the island still flooded. No screen measured it per region before
   this gate.
2. **Perennial adults** on 20261208: berry bushes keep 0.73 of their day-119
   adults, against 0.5 required. Berry is the lowest species on all five
   climates.
3. **Everything else has wide margins.**
   - Flooding peaks at 2 beds of 157,512, and no run lasts two days.
   - Nutrients move under 1%.
   - Every spring's germinations spread at least 94 m.
   - The oak's low of 6 is its opening count; it ends at 22–29 plants.

**Named body levels read +0 mm on every climate.** The pond, lake and sea
sit at their spill levels in both years. The measure does move: in
candidate 1 stream bodies changed by −41 and −17 mm. A unit test holds it at
50 mm and fails it at 51.

## Plant losses

- **Sprout starvation is crowding.** In year 3, 264–315 of each climate's
  starved sprouts were limited by shade and 3–11 by drought. Candidate 1
  lost 300–339 to shade in year 3, plus 3–27 to flood; candidate 3 lost
  none to flood.
- **The perennial sprout rule is not gated on the island.** W2.1's plants
  row gates "no perennial starves past the sprout stage". It reads 0 on
  every climate here, so it would pass.
- **Annual and mushroom cold deaths** are the expected autumn kill of plants
  that return from seed; spring germination (item 4) passes on every
  climate.

## Where the island dries in summer

Jérôme asked where the dry summer beds are before ruling on item 2.

**Method.** [`testdata/drying_test.go`](testdata/drying_test.go), copied
into `cmd/worldlab` for the run, replayed each climate's 30 judged summer
noons (days 75–89 and 135–149) from the candidate 3 checkpoints. It used `verify-island`'s own replay and open beds, and
classed each bed's root zone as `sampleSeasons` does. Its totals equal
`verify-island`'s drying rows in every region of every climate. The tables
come from `dry_analyze.py`, `dry_steps.py` and `dry_cross.py` beside it.

**Mostly step lips.**
- A soil patch is 2 × 2 m (4 × 4 columns). Where a one-block step crosses a
  patch, it has an upper and a lower bed.
- The upper beds are 23,552 of the 157,512 counted beds. They are dry on
  40–55% of judged noons and hold 53–60% of all dry bed-noons.
- The lower beds, at the foot of the step, are among the wettest ground:
  3.2–4.2%.

| Bed | Beds | Dry share of its noons | Share of all dry bed-noons |
| - | - | - | - |
| Upper bed of a stepped patch | 23,552 | 40.2–55.4% | 53.2–59.6% |
| Flat patch, one soil | 81,600 | 6.3–10.6% | 30.8–37.3% |
| Lower bed of a stepped patch | 24,364 | 3.2–4.2% | 4.2–5.0% |
| Flat patch, two soils | 12,888 | 4.6–7.3% | 3.3–4.0% |
| Middle bed of a stepped patch | 1,412 | 15.3–22.0% | 1.3–1.5% |

**Why the lips dry: read from the code, not measured.**
- Each patch has one water table, set from its mean bed elevation
  (`groundwater.go`).
- Capillary rise feeds a zone only while that table is within 250 mm of
  the zone's bed.
- In summer the table falls out of reach of the upper bed, which sits
  0.5 m above the lower one. The lower bed keeps its supply.
- Raised ground drying first is physical. One table per 2 m patch makes the
  contrast between the two sides of a step sharp.
- No run isolates this. Zone size correlates as well: a lip's zone covers
  part of its patch, and beds in zones of 4–8 columns are dry on 28% of
  noons against 8% for zones that fill the patch (20261207).

**Flat ground still exceeds 5%.**
- Flat single-soil patches are dry on 6.3–10.6% of noons.
- Most of the island is grass or forest floor: 100 mm of root zone
  draining at 8 mm/h.
- W2.1 met its under-5% rule only after giving the seasons lab's plots
  peat: 160 mm, draining at 2 mm/h. On grass, the lab's southwest had
  also exceeded 5% ([ADR 0022](../../../adr/0022-four-seasons.md)).

**By soil and shape** (share of judged noons below 200‰):

| Bed | Grass, forest floor, meadow | Sand and dune sand | Other soils |
| - | - | - | - |
| Flat patch, one soil | 5.2–8.3% (67,040 beds) | 10.4–20.5% (9,688) | 12.9–21.3% (4,872) |
| Flat patch, two soils | 4.6–6.7% (8,564) | 8.1–15.6% (1,347) | 2.9–5.1% (2,977) |
| Upper bed of a stepped patch | 41.6–55.4% (18,688) | 42.2–70.5% (2,150) | 29.6–48.2% (2,714) |
| Lower bed of a stepped patch | 3.6–4.5% (18,988) | 2.4–3.8% (2,754) | 1.2–2.0% (2,622) |

- Flat grass alone exceeds 5% in at least one region on every climate:
  up to 11.7% (northeast, 20261207), and 2.2–11.7% across regions and
  climates.
- So gating W2.1's rule on the island would need a change to the soils as
  well as to the step lips.

**The tilled bed is dry on 9–19 of its 30 judged noons on every climate.**
- Its 12 cells sit on the knoll's top step at y 26: x 262–267, z 278–279
  in volume cells.
- Its four west cells are upper beds of a stepped patch; the other eight
  share a flat patch with another soil.
- This matches the flax drought stress Task 4's review found on the bed's
  west cell after harvest.

**Not the beaches or the quarry, and not the plants.**
- Sand and dune sand hold 13–18% of the dry bed-noons.
- Beds with a living plant on them dry about as often as bare ones:
  11.4–17.4% against 11.2–16.6%.
- No bed is dry on every judged noon; drying comes between summer rains.
  On each climate, 42,962–53,454 beds are dry on at least one noon, and the
  rest never are.

## Held-out climate 20261231

**It passes: 8 of 8 criteria.** Run once, after the five gate climates
passed, from the same binary, and never tuned against:

```
worldlab vegetation -case island -seed 20261231 -out c3-20261231    # 3,036 s, 562 MB resident, 775 MB on disk
worldlab verify-island -out c3-20261231                             # exit 0
```

Final hash `048c016683919a4a…`; all 180 days replay and match.

| Criterion | Limit | 20261231 |
| - | - | - |
| 3 Fewest living perennials at a year's end | > 0 | 17 (oak, day 59) |
| 4 Fewest spring germinations, years 2–3 | > 0 | 31 carrot |
| 4 Fewest soil steps with a fruiting plant | > 0 | 1,201 carrot |
| 5 Gated winter deaths | 0 | 0 |
| 6 Lowest perennial adults, day 179 ÷ day 119 | ≥ 0.5 | 0.87 berry |
| 6 Shortest spread of a spring's germinations | ≥ 30 m | 94.5 m |
| 7 Most flooded beds on a sample, of 157,512 | ≤ 1% | 2 |
| 7 Longest flooded run (samples, four a day) | ≤ 15 days | 2 |
| 8 Soil water per region, year means | ±10% | −6.4% SE |
| 8 Groundwater per region, year means | ±10% | −3.4% SE |
| 8 Soil nutrients | ±10% | −0.6% |
| 8 Pond, lake and sea levels, year means | ±50 mm | +0 |

Reported:
- Summer drying below 200‰: 6.1–14.6% by region, so it fails W2.1's
  under-5% rule as the gate climates do. In-range share is 82.2–89.0%.
- Snow, ice and frozen ground pass.
- Annual cold deaths 106/87/131 and mushroom cold deaths 11/3/6 in years
  1/2/3.
- Awake perennial sprouts starved outside winter: 12/92/385. Year 3 is above
  the gate climates' 270–324.
