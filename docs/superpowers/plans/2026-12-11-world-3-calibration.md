# W3 calibration

## Soil law 1

These are engineering choices for the first comparison runs. The small fixtures in [soil_test.go](../../../internal/world/soil_test.go) pin the coefficients and windows below. They use elapsed simulation milliseconds. They hold weather fixed for individual comparisons. The seeded weather law and its random streams stay unchanged.

### Installed materials

The initial profiles apply by slug across all maps that use this material table. Each 0.25 m² support opens with the listed share of its capacity and the listed nutrient stock. Groundwater opens at 250‰ of 200 mm capacity per supported column. No installed material adds a compost dose. The island geometry and weather law stay unchanged.

| Material slugs | Capacity (mm) | Infiltration (mm/h) | Drainage (mm/h) | Opening fill (‰) | Nutrients | Mud eligible |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| grass, meadow_grass, forest_floor, autumn_floor, glade_moss, marsh, dirt, path, tilled_soil, pond_bed | 100 | 20 | 8 | 500 | 50 | Yes |
| sand, dune_sand | 40 | 60 | 24 | 500 | 10 | No |
| clay | 120 | 4 | 2 | 500 | 30 | Yes |
| bedrock, stone, rock, ore, plank, log, cobble, cut_stone, brick, clay_tile, thatch | 0 | 0 | 0 | 0 | 0 | No |

[TestW3InstalledMaterials](../../../internal/world/water_island_test.go) gives one isolated support per material 60 mm of rain in saturated air. Over one hour ordinary soil absorbs 5,000 mL and drains 2,000 mL. Sand reaches its 5,000 mL of spare capacity and drains all 5,000 mL. Over a separate 15-minute window it absorbs 3,750 mL and drains 1,500 mL before either rate is capped. Clay absorbs 1,000 mL and drains 500 mL. Impervious surfaces absorb and drain zero. These are first comparison values for the three response times. The separate playable bundle provides the new finite sources.

### Supply and rate limits

Each wet 0.25 m² column contributes 250 mL per mm. Multiply the configured infiltration rate in mm/h by 250 and the elapsed milliseconds. Divide by 3,600,000 to get mL, carrying the remainder in the zone. Each wet bed supplies at most its allowance, including any rate credit carried once through a zone join. A bed draws from its film first and may request the balance from finite water immediately above it. Dry columns lend no area. Whole mL must fit alongside any credited µL already in the receiving zone. Unused whole demand expires.

A pending request holds both source volume and receiving capacity. It contributes zero new stored water. The liquid writer owns the matching debit and credit. A fixed sea or spring supplies no soil water. At the reference 100 ms tick the soil cadence is 3,000 ticks. With a 700 ms tick the interval is 429 ticks or 300,300 ms. At 120 mm/h a single wet column then absorbs 2,502 mL with half a mL of rate credit.

### Temperature

One zone shares an area-weighted target. Let L be regional daylight in permille after cloud attenuation, truncated to a whole permille. Exposed beds transmit that light and sheltered beds transmit zero. Water transmits direct light to the bed.

```text
target (deci-°C) = air + floor(80 × L × exposed beds / (1,000 × beds))
τ (ms) = 3,600,000 + floor(10,800,000 × water µL / capacity µL)
change = (target − soil) × elapsed ms / τ
```

The time constant rises from one simulated hour when dry to four hours when saturated. Retain changes in signed units of 1/3,600,000 of a tenth of a degree. Integer division truncates toward zero. Update after infiltration and before root demand. A roof changes the subsequent target while preserving stored heat.

### Evaporation

Demand for one column uses the following curve. Temperature T is in tenths of a degree Celsius. Use the new soil temperature for bare soil and the regional air temperature for surface water. Humidity H and effective light L are in permille.

```text
warmth = clamp(T + 100, 0, 600)
exposure = 4 × (500 + L) in the open, 500 under solid cover
mL = warmth × (1,000 − H) × exposure × elapsed ms / (4,000,000 × 3,600,000)
```

Retain the division remainder at the land support or the lowest cell of each continuous vertical run of water, including through a dry interval. One demand applies to a water surface, to an uncovered film, or to soil with no overlying water supply. Sheltered surfaces receive a quarter of the dark rate. Limit loss to available whole mL after roots. Charge open-water loss only when the liquid writer settles the request.

### Fixed comparisons

| Fixture and observation window | Expected result |
| --- | --- |
| One dry bed, 4 mm rain, 30 °C, 0% RH, darkness, one hour at 0, 1 and 4 mm/h infiltration | Absorb 0, 250 and 1,000 mL. Lose 200 mL from the remaining film in the first two cases and from soil in the last. |
| One finite litre over a dry bed, 3 mm/h infiltration, same dark weather, two one-hour requests before settlement | Reserve 750 mL for the bed and 200 mL for evaporation in hour one. Only 50 mL remains free in hour two. Neither reservation funds roots yet. |
| One film, noon at the equator, zero tilt, no clouds, 30 °C, one hour | Lose 600, 300 and 0 mL at 0%, 50% and 100% RH. At 0% RH lose 300 mL at 10 °C or 50 mL under a roof at 30 °C. |
| Three 10 °C soils, 34 °C air, darkness and saturated air, five minutes | Dry soil reaches 12 °C, half-full soil 10.8 °C and saturated soil 10.5 °C. |
| Dry beds starting at 12 and 8 °C under identical dark 10 °C air | Temperatures still differ after five minutes and both read 10 °C after 120 further five-minute steps. |
| Saturated beds starting at 40 and 0 °C, dark 20 °C air at 0% RH, one hour | They reach 35 and 5 °C and lose 225 and 75 mL from soil. |
| Two 1 L pools separated by a solid deck, dry 30 °C air, darkness, twelve five-minute steps with restart after the first | The upper pool reserves 200 mL for evaporation and the sheltered pool reserves 50 mL. Adding a roof above both reduces the next hour to 50 mL per pool. |

## Shallow groundwater in soil law 1

The [groundwater fixtures](../../../internal/world/groundwater_test.go) use small strips and isolated columns. The coefficients below are engineering choices for the first comparison runs. Only a root-bearing material with a positive drainage rate connects to the shallow reserve. A zero groundwater capacity disables this exchange.

### Storage and elevation

Each supported column contributes its 250 mL/mm to patch capacity once, including where there are multiple levels. The table follows the mean elevation of the lowest permeable support in each permeable column. A higher deck leaves that reference unchanged. Elevations include the block volume's vertical origin.

```text
base mm = floor(mean permeable bed top mm) − 900
head mm = base mm + floor(stored groundwater µL / groundwater capacity mL)
```

The modeled rise from empty to full is 1,000 mm. At 90% fill the table reaches a level bed. A hollow can intersect it sooner. Neither the fraction of fill nor the head creates any water.

### Transfer order

1. Above half of soil capacity, a zone can drain at its material's mm/h times 250 mL/mm per bed. Test the starting head against each bed. A table at or above that bed prevents downward drainage. Limit the debit to whole mL of excess and unused reserve space. Drainage fractions follow the existing zone split and join rules.
2. Freeze all heads and balances after drainage. A pair of cardinal patches exchanges through aligned permeable columns on the common edge. Each matched pair conducts 1 mL/h per mm of positive head difference, capped at 1,000 mL/h. Scale total outgoing requests to stock, then incoming requests to spare capacity. Each scaling takes differences of successive cumulative shares rounded down in north, east, south, west order of travel. Debit only accepted amounts.
3. Before crediting incoming transfers, allow one coastal outlet per patch where a permeable bed has a face against an actual sea cell. Apply 1 mL/h per mm of positive head above that sea, up to 1,000 mL/h. Count it once in groundwater-to-sea loss. A map edge and a fixed spring provide no outlet.
4. When the table is at most 250 mm below a permeable root zone, return up to 2 mm/h per contributing bed to dry roots. Stop at half soil capacity and preserve the space held for pending pool water. Then release up to 1,000 mL/h to the lowest intersecting open bed. Include any finite water level and whole mm of film in its outlet elevation. Break ties by (z,x,y). A fixed body cannot receive a seep. Both sea and seep releases are capped by the stock above their outlets.
5. Credit transfers to neighbouring reserves and wake the receiving patches. The new water becomes available for onward flow on the next soil step.

All rates use elapsed simulated milliseconds divided by 3,600,000. Keep the fractional mL allowance for each outgoing direction, coastal loss, capillary return and seep at the patch across steps, edits and saves. It contributes zero stored water. Each whole-mL transfer leaves credited µL intact.

### Fixed comparisons

| Fixture and observation window | Expected result |
| --- | --- |
| One saturated 25 L bed at 12 mm/h over an empty 50 L reserve, one hour | Drain 3,000 mL. At 50.1% initial soil fill only 25 mL is available. |
| Four-column patches along a single strip, 0.5 m step down from A to B, level B and C, 100 L in A and zero elsewhere | One hour moves 1,000 mL from A to B. The next hour moves 5 mL from B to C. Sealing their only connecting face stops exchange across that edge. |
| Two equal requests competing for 5 mL of stock or space | Grants of 2 and 3 mL in either enumeration order. |
| One 25 L bed, 50 L reserve, dry roots, one hour | At 65% reserve fill return 500 mL. At 64.9% return none. A 24,750 mL reservation leaves 250 mL free. |
| Same reserve at 90.1% fill under a half-full bed, two hours | Release 50 mL total to the film. Reabsorb it once. |
| One bed at 1,500 mm, 75% reserve fill, sea at 1,100 mm, one hour | Export 250 mL. At 50% fill or lower, a sealed bank, a spring or a closed edge, export zero. |
| Two saturated 25 L beds at 12 mm/h, one full and one empty 50 L reserve, 30 °C darkness with one hour at 100% RH followed by 144 five-minute steps at 0% RH | The charged wetland retains saturated soil and film through all 12 dry hours. The draining bed ends below half soil capacity. Each loses 2,400 mL to evaporation, from film and soil respectively. |

## Plant response in soil law 1

The [root fixtures](../../../internal/world/roots_test.go) use one taproot per flora entity. The pivot selects its half-open horizontal cell. Its base must meet the top of a soil-bearing support within 10⁻⁹ block heights. Other layers, nearby footprint cells and static scenery contribute no additional roots. Removing a plant ends its history. Loss of support stops withdrawal and stresses the plant until contact resumes.

### Demand and grants

Each soil step samples the zone after heating and before evaporation. Potential demand at full activity is **2,400 mL and 48 nutrient units per manifest day**. Let T be soil temperature in tenths of a degree Celsius and L be effective surface light in permille. All divisions below round down.

```text
thermal activity = clamp(min((T − 20) × 10, (420 − T) × 10), 0, 1,000)
activity = min(thermal activity, floor(L × 1,000 / 300))
numerator = daily demand × activity × elapsed ms + prior remainder
request = floor(numerator / (1,000 × dayLengthMillis))
```

Demand is zero in darkness and at or beyond 2 °C and 42 °C. It rises linearly to full activity at 12–32 °C and at least 300‰ light. Keep the division remainder separately for water and nutrients on each plant. Grant each request up to the credited whole stock in ascending entity ID order. Unmet whole demand expires. Transpiration and nutrient use count only actual withdrawals.

### Condition and exposure

Condition starts at 700‰, stays within 0–1,000‰ and carries its fraction in units of 1/3,600,000 of a permille. Apply the first limiting factor below to each interval. Rates are per 3,600,000 elapsed simulation milliseconds. Growth stages, planted ticks and resource quantities have no role in this calculation.

| Factor | Criterion | Change per hour |
| --- | --- | --- |
| Unsupported | No contact with a soil bed | −120‰ |
| Flood | Committed depth plus whole mm of film at least 125 mm for more than 30 continuous minutes | −120‰ |
| Waterlogged | At least 950‰ of soil capacity | −120‰ |
| Drought | Below 200‰ of capacity or an incomplete water grant | −120‰ |
| Nutrients | Empty stock or an incomplete nutrient grant | −120‰ |
| Cold or heat | Below 12 °C or above 32 °C | −120‰ |
| Shade | Less than 100‰ light, including night | −18‰ |
| None | Adequate supply, temperature and light | +90‰ |

Measure stock and moisture immediately before each plant's grant, including credited µL. A plant taking the last full unit has enough for that request. Submergence uses elapsed milliseconds and includes pending water. Only time beyond the 30-minute allowance contributes flood stress. Apply ordinary condition rates during the allowance. Depth below 125 mm resets the timer even if the bed still has contact.

### Fixed comparisons

| Fixture and window | Expected result |
| --- | --- |
| Clear noon held fixed, 24-hour day, 25 L bed, 22 °C air, 30 °C soil, twelve five-minute intervals | At half fill, condition rises from 700 to 790‰. Dry soil falls to 580‰. With 125 mm of standing water on the half-full bed it reaches 685‰. At 124 mm it reaches 790‰. |
| One hour each at 7 °C and 37 °C, under a solid roof, and in full light at 30 °C | The respective water withdrawals are 50, 50, 0 and 100 mL. After relief each stressed plant recovers by 90‰ in the next hour. |
| Two plants sharing 125 mL and three nutrient units for one hour | The lower ID gets 100 mL and two units. The other gets 25 mL and one unit in either insertion order. |
| Half-full beds starting at 5 °C and 30 °C under the same clear 22 °C air | After heating, the first five-minute grants are 3 and 8 mL. Temperatures and condition converge within 180 further intervals. |
| A 32 L pool above a half-full bed, clear noon held fixed at 22 °C and 0% humidity | Within 820 five-minute exchanges the pool loses contact. The damp soil still supplies the next request. Over 150 more intervals the soil dries, and restart at contact loss reproduces every grant, balance, condition and hash. |
| Installed 12-hour clock with clear noon and suitable grass and tilled soil | Each of the three installed flora takes 200 mL and four units in one hour. Scenery contributes zero. |

## Measured experiments

Run `go run ./cmd/worldlab hydrology -case NAME -out DIR` from the repository. Give each run a new directory. The default sample period is 3,000 ticks. Tick zero, the final tick and the design's comparison ticks are always sampled. Increasing `-ticks` extends observation past the required window. The original forcing intervals keep their declared endpoints. Single cases have one report. Paired cases have `control/report.json`, `treatment/report.json` and `comparison.json`.

The short cases use 100 ms ticks, a 12-hour manifest day and seed 20261211. Intervals in the table are half open. Rain rates are mm/h. All unspecified intervals and regions in the required short runs have zero forced rain. Coordinates are local support blocks. Condition and light use permille. The measurements below come from the initial command-line acceptance run.

| Case | End tick and intervention | Observed comparison |
| --- | --- | --- |
| Pulse | 16,632,000. Apply 40 from 0 to 36,000 over 512 exposed 0.25 m² columns. | All 5,120,000 mL enter the catchment and all four regional rain fractions close. At 33,000 the hollow reaches 128 mm. Peak finite water is 2,358,000 mL. At 16,416,000 the catchment still holds 162 mL of film. At the end there is zero film and zero finite water. Open, film and soil evaporation total 2,365,040, 66,960 and 2,688,000 mL respectively. |
| Flood | 8,640,000. Apply 75 to the northwest upper pool until 18,000. The lower bank and sheltered outlet receive no direct rain. | The saddle floods at 6,000. The bank at (8,3,7) has 44 mm at 15,000. At 81,000 it loses contact, holds 84,150 mL of zone soil water and grants 17 mL to its root. That zone ends dry. The wet stone has no soil reserve. The sheltered gravel outlet goes from dry to 11,250 mL of soil water. At 87,000 its 83 mL film matches the first groundwater discharge. Cumulative seepage reaches 7,083 mL. |
| Wetland | 252,000. Compare an empty and a full shallow reserve under 216,000 dry ticks followed by 120 until the end. Both start with a saturated four-bed gravel zone and an 8 L pond. | The control loses its last cell at 15,000 and has 18,268 mL soil water at 216,000. Its new pool reaches 632 mm at 219,000. The treatment maintains 40,000 mL of soil water throughout the dry window. |
| Heat | 864,000. A four-day year at latitude −45° supplies a cold sunlit interval. A shallow reserve starting at 850‰ replenishes the two garden beds to exactly half capacity. Only the treatment builds a physical roof, at 61, and removes it at 36,021. | At 39,000 the beds both hold 12,500 mL with zero remainder at 332‰ light. The previously open bed is 9.9 °C and grants 13 mL. The previously shaded bed is 9.1 °C and grants 11 mL. Both end at 18.1 °C and grant 17 mL. The separate initially dry and wet comparators warm 1.2 and 0.5 °C respectively by 36,000. |
| Materials | 216,000. Both arms complete 12 dig, build, craft and gather commands. Compare one compost placement with a loam fill, then 20 from 3,000 to 147,000. Restart at 36,000. | Compost adds 25 nutrient units. The garden takes 12 vs zero nutrients and ends at condition 557 vs zero. In isolated single-material catches under identical rain, retained/recharged mL are loam 20,334/3,666, peat 16,000/0 and gravel 9,500/22,000. |
| Cover | 144,000. Both arms cut the channel and build a deck. Only the treatment covers the garden from 61 to 36,021. Apply 36 from 6,000 to 36,000. | At 18,000 the treatment garden receives zero light and takes zero root water. The section below its dry deck has 143 mm. Soil under the cabin entity still receives rain and 577‰ light. Removing the physical roof restores light and root activity. Both actors remove their deck at 42,021. The exposed stone section then has 157 mm of water and 637‰ light. |
| Irrigation | 72,000. Only the treatment submits the bank dig at 1. | At 21 the dig completes. The section and garden receive water at 25. Final whole-world infiltration is 48,000/96,000 mL control/treatment. Downstream soil water is 0/47,616 mL, root uptake 0/384 mL and condition 460/687. |
| Sites | 72,000. Swap the two dry/damp plots. A common physical wall opens after four legal digs at 81. | The observer first sees the western plot at 81. It chooses the central damp plot in control and the newly visible western damp plot in treatment. The far flooded plot supplies no detailed observation. The damp, flooded and dry plant conditions are 880, 565 and 460. |
| Building | 4,320,000. Build a low and raised approach. Apply 300 from 0 to 3,000 and 1,000 from 3,000 to 7,800. The first shower provides a shallow observation before the second layer floods. | At 41 both approaches are available. Low/raised depth is 176/0 mm at 3,000, then 943/229 mm at 9,000 with only the raised route available. At the end both reopen at 494/0 mm. The actor stays outside both destinations. |
| Seams | 72,000. Translate the channel by eight blocks across a chunk edge in a wider non-square volume with a shifted origin. Open the plug at 18,021 in both arms. Also run separate inland, coastal and two-spring layouts. | Both sections first flood at 18,025 and match in depth, field values and transferred water at all comparison ticks. The actual coast excludes 2,560,000 mL rain and takes 13,160,800 mL surface outflow. The two springs supply 10,000 mL at tick 5 and fill separate pools. |

Each arm records the water and nutrient identities. All ten short cases and the six supplementary catches closed at zero mL, zero residual µL and zero nutrient units. Each tick checks the water and nutrient identities by remeasuring changed field patches and accounting for the current liquid and atmospheric stores. It also checks root grants against ledger credits, finite-body credits, current passability and pending-water age. A separate full sum of the stores runs at samples, including the named checkpoints and end. The field and body CSVs retain sub-litre film, fractional storage, signed transfers, body levels and volumes. Area uses 0.25 m² per support, with separate columns for total, exposed, inundated and soil-bearing support. RAM in the short reports is sampled process heap allocation. Timing and heap use may vary between runs.

Seasonal cases `island` and `basins` use the installed clock and seed 20261207, their non-creature inhabitants and unforced weather. Their required end is 51,840,000 ticks, two 60-day years. Tick 19,883,743 is an extra sample and named checkpoint. Use the field series, body levels, volumes and budgets to compare with the W2 day-47 record.

## Task 17 measurements and seasonal gate freeze

Use seed 20261207, the installed 100 ms step and 12-hour day, the original non-creature entities, and natural weather for both seasonal runs. Keep every one of the 51,840,000 steps in each layout. Sample every 3,000 ticks, plus named comparison ticks including 19,883,743. Keep the day-47 and final kernel checkpoints with their experiment binding sidecars. Task 17 changed derived indices and work measurement only. The coefficients, intervals, transfer ordering, simulation inputs and history retention for the gate are those used by Task 14.

The production schedule is weather 1 every 3,000 ticks, rain 2 every five, soil 1 every 3,000, liquids 3 every five and actions 2 every tick, all at phase zero. The island and basins bundle IDs are respectively `da4f4c6a6e87896607dae11f21a7266df1fa64d676645c7573645bdee050d6b5` and `2656c68e13268919d664757a02ccc56188347f2d065aec85a12d1af56e059b6e`. The experiment identities, SHA-256 over the deterministic JSON array of bundle ID, seed entities, ordered commands and rain intervals, are respectively `4916c2bcbdcc0807f7e9a31e5598be16aa6ccda5fcaaf861d6c9ca6b95189767` and `89197729968b698499e797d688238f7300ffcb13a0d816b63e6716c83c5aa0b4`.

### Work definitions

- Active patches are the current awake keys. Soil patch visits count the patches selected for exchange, including thermal wakes. A column inspection counts a rain-catch support inspected in the simulation, an absorption bed, a land evaporation support, an open-water evaporation run, a water-column index refresh, or a surface landing lookup. Multiple inspections can concern the same horizontal coordinate or different heights at that coordinate. Startup, restore and observation are excluded. These counters measure specified field loops and do not count all memory reads or liquid classification.
- Route visits count iterations of the persistent surface traversal. A water step spends at most 8,192. Its remaining seeds include the in-progress seed. A queued pool holds water at its bed. Its age is the current tick minus the tick when that offer began. The peak age covers all offers, including ones kept through local losses. A body-capacity denial includes a funded formation deferred at initial classification when all 256 slots are occupied. If a preceding admission fills the final slot, or a pending split reserves it, the writer rechecks the remaining candidates and counts the formations deferred there. A sleeping retry costs zero reconsiderations. The physical passability check runs independently on every lab tick.
- Liquid writes, charged chunks and split visits come from the writer's shared per-tick budgets of 256, 192 and 8,192. Charged chunks include wettable neighbours admitted against the budget even when their existing wet bit needs no change. Exported chunks count present chunks including stamped empty chunks, with a limit of 5,120. Measurement-only values are absent from saves and hashes. The private measurements file contains cumulative operations and peak gauges. An absent counter means zero observed work.
- On 32- and 96-block-wide layouts, the same two isolated storm cells took two soil patch visits, 40 column inspections and eight route visits. Six such cells in the 96-wide layout took six patch visits, 120 inspections and 24 visits. The settled water-only tick used zero field column inspections and zero route visits in all three cases. A continuous 4,608-column storm exhausted its first 8,192 visits, survived a checkpoint in that state and drained the queue. Width still affects the memory required for the cold terrain and its page directory.
- A water-page probe counts one populated horizontal chunk tested by the soil evaporation pass. Empty pages have no directory entry. An edit-region inspection counts one supporting bed examined when deriving the edited patch’s old and new rain membership. Inserting a new permeable bed into an empty patch, then running another exchange after the two-cell storm, took one region inspection, one water-page probe and 56 column inspections at both widths. At width 96 the six-cell storm took one region inspection, two page probes and 124 column inspections. The complete fork, edit and exchange benchmark included directory copies and sorted record moves. It took 24.49/24.81 µs and 22,304/22,320 bytes at widths 32/96 for two cells, and 25.91 µs and 24,264 bytes for six cells at width 96. A separate fully awake reference and a mid-queue restore reproduced every subsequent event and the state at two soil exchanges. The newly exposed bed took 1,250 mL.

### 100,000-tick comparison

Apple M2 Pro, macOS 27.0.1, darwin/arm64, Go 1.27.4, default build flags. W2 used `7960e1e`. Each row used unforced island weather, the same clock and seed, and all non-creature entities. The existing independent island preflight continued on the host. RSS is the process maximum from macOS `/usr/bin/time -l`. Timings include normal OS scheduling and GC.

| Run | Elapsed for ticks | Ticks/s | p50 / p95 / max tick, ns | Peak RSS, B | Checkpoint, B |
| --- | ---: | ---: | --- | ---: | ---: |
| W2 single-owner lab | 0.295 s | 339,290 | 83 / 14,750 / 248,959 | 90,636,288 | 6,780 |
| W3 single-owner lab | 3.014 s | 33,180 | 83 / 5,792 / 32,133,834 | 246,022,144 | 10,612,683 |
| W2 staged production with file log | 2.129 s | 46,977 | 3,084 / 20,125 / 12,360,125 | 95,338,496 | 6,779 |
| W3 staged production with file log | 11.140 s | 8,977 | 4,292 / 13,792 / 89,279,667 | 325,632,000 | 10,612,682 |

Single-owner timing streamed the ticks with no retained history and then serialized one checkpoint at tick 100,000. W2/W3 serialization took 0.164/29.717 ms respectively. W2 has no field work. W3's first 100,000 ticks completed 540,672 soil patch visits, 23,038,075 column inspections, 15,705 water-page probes and 8,257,404 route visits. Peak outstanding seeds reached 35,019. Peak water bodies, exported chunks and writer cell writes per tick were 10, 2,258 and 15.

Both production benchmarks used the real stage/commit path with a file checkpoint every 600 ticks, the longest installed operator setting. They retained the newest three and checked the latest bytes by closing and reopening the file log. There were 167 successful writes including tick zero. The last checkpoint fell at 99,600. Mean W2/W3 checkpoint tick time was 8.270/45.166 ms, including serialization and I/O. Mean checkpoint commit I/O alone took 8.186/14.408 ms. For each real tick duration, the running 10 Hz backlog was `max(0, prior backlog + duration − 100 ms)`. Both runs had zero peak and final backlog. This measures the stated cadence on this host.

### Seasonal runtime and retention estimate

The same day-47 checkpoint advanced 100,000 exact ticks to 19,983,743. With per-tick balance and passability checks, its pre-optimization 22.201 s became 5.260 s. Both final hashes were `4e260f8cec3746de2de792c3c5ea1c16d146e86c6c13b09a5136b206fdaada89`. Both digests over successive deterministic event JSON records were `fe695ede30e86bdf6022662fb495ba5b58f87d2f1379d7411b531092cfe95c8a`. All three residuals were zero. A separate timing used the actual trial observer with CSV output, private site reads, checkpoints and 3,000-tick samples. It took 3.640 s cold and 6.242 s from day 47. The late observer reached 16,020 ticks/s, recorded 25,092 water-page probes and 8,556,214 route visits and peaked at 75,553 seeds. It wrote 116,716 CSV bytes and its two raw checkpoints occupied 16,181,807 and 16,184,138 bytes.

- **Island.** Scaling the late observation gives about 54 minutes and 93 MB for both checkpoints, CSVs and summaries. This extrapolation includes expensive wet activity. Weather, body count and active queues vary over the two years. At 29 million ticks the pre-optimization CLI had written approximately 31 MB of CSVs and its first checkpoint, consistent with that space estimate.
- **Basins.** The complete independent, unforced Task 14 CLI preflight needed 58.84 s and retained 28,241,497 bytes, including both checkpoints. Budget roughly one minute and 29 MB. Both layouts together are projected at roughly 55 minutes and 122 MB. The final Task 18 runs will supply actual durations and retention.

Raw logs and standalone timing sources are under the ignored `.data/task17/` directory. The reviewed implementation’s repeated W3 measurements are under `.data/task17/fix1/`. Repeat the range and staged checks with `go test -count=1 ./internal/world/ ./internal/runtime/ -run W3WorkBounds -bench W3Catchment -benchmem`. Use `-run '^$' -bench '^BenchmarkW3CatchmentStaged$' -benchtime 100000x` in the runtime package to repeat the full staged measurement.

### Natural rain, soil and visible plant condition

The installed southeast carrot sprout, `ent_000031` at (261,17,275), began its first storm in daylight. Between ticks 39,000 and 45,000 its region's clear-sky light increased from 0.421 to 0.476 while cloud cover increased from 0.568 to 0.882. Effective daylight fell from 0.242 to 0.161 and natural rain rose from 0 to 27 mm/h. The accumulated regional fraction had yet to reach a whole mm at 45,000. By 48,000 the island had admitted 31,461 L more rain, the carrot's bed had risen from 99,405 to 101,398 mL and it granted the full 7 mL root request. At 51,000 the bed held 103,387 mL and condition was 782‰. This short sequence establishes that the unforced weather reached the bed. The following comparison isolates the contribution of rain to a visible change in plant condition.

A second cold run kept the island, weather RNGs, clock and inhabitants, with a single intervention. It set the admitted northeast rain rate to zero for ticks [11,700,000, 12,210,000). The northeast berry bush, `ent_000010` at (265,17,249), started that interval at 220,889 mL of zone water, condition 967‰ and 16 mL of root uptake in both runs. At 11,946,000 the natural region had zero daylight, 85.6% humidity, air at 15.5 °C and rain at 20 mm/h. The storm contributed to saturation and later flooding. The root's light exposure matched across all the selected comparisons.

| Tick | Natural zone water (mL) | With local rain suppressed (mL) | Natural condition | With local rain suppressed |
| ---: | ---: | ---: | --- | --- |
| 11,730,000 | 223,746 | 219,746 | 1,000‰, healthy | 1,000‰, healthy |
| 11,979,000 | 382,464 | 343,818 | 937‰, waterlogged | 946‰, shaded |
| 12,081,000 | 399,964 | 398,469 | 597‰, drooping | 801‰, healthy |
| 12,171,000 | 399,983 | 399,887 | 297‰, wilted | 501‰, drooping |
| 12,177,000 | 399,983 | 399,956 | 277‰, flood stress at 125 mm | 481‰, waterlogged |

The first condition difference occurred at soil tick 11,979,000. Whole-island rain admission at that point differed by 131,404 L. Both runs subsequently waterlogged the bed as other sources continued to supply it. Earlier exposure in the natural case accounts for the lower condition even when their final zone stocks were nearly equal. The condition bands are those used for visible flora by the ordinary observer. The separate run's complete selected series is in `raincontrol.csv` and the joined field, weather and condition readings are in `plant-trace.csv`.

### Two-year gate on the reviewed solver

Both layouts ran from their original seeds through all 51,840,000 ticks. Each produced 17,281 regular budget samples plus the exact day-47 checkpoint. The independent verifier re-summed every recorded water, fractional-water and nutrient identity and authenticated both saved checkpoint files against each layout's frozen input identity. All residuals were zero. No tick reported a funded, unrepresented depth that would have left a blocked route passable. The reports retain the first offending tick when an invariant fails.

| Layout | Wall time including CLI startup | Simulation ticks/s | Peak RSS (bytes) | Retained result files (bytes) |
| --- | ---: | ---: | ---: | ---: |
| Island | 2,715.19 s | 19,095 | 394,297,344 | 88,990,423 |
| Basins | 40.42 s | 1,296,333 | 37,224,448 | 28,241,795 |

The retention figures sum the result directory's file lengths, including both full checkpoints. The per-case timing log, binaries and build caches are outside that directory. The table below uses whole litres for finite water and counts the union of inundated columns at 0.25 m² per column. The island includes the sea footprint. Fixed sea and spring bodies contribute area without finite volume.

| Layout | Opening finite L / m² | Day 47 finite L / m² | End of year 1 finite L / m² | End of year 2 finite L / m² |
| --- | ---: | ---: | ---: | ---: |
| W2 island | 814,875 / 25,310 | 1,654,640 / 28,343 | 2,015,250 / 28,343 | 2,015,250 / 28,343 |
| W3 island | 814,875 / 25,310 | 6,801,472 / 39,050.5 | 6,974,507 / 39,359 | 6,974,164 / 39,359 |
| W3 basins | 3,600 / 12.5 | 219,185 / 259.25 | 280,870 / 276.5 | 280,812 / 276.5 |

At day 47 W2 had credited 1,859,336 L of direct rain to finite bodies. W3 admitted 49,770,471 L over its exposed catchment. The W3 island held 5,146,832 L more finite water and its water footprint was 10,707.5 m² larger at that instant. Its other stocks included 4,042,712.450 L of root-zone water, 9,165,323.333 L of shallow groundwater and 8,207.100 L of film. All stocks together were 20,017,714.883 L at that checkpoint.

The W2 coverage reference uses daily samples plus the exact checkpoint. W3 samples the budget every 3,000 ticks. These ranges and declines describe recorded samples in the two successive 60-day intervals, including the shared boundary. A decline is the largest observed fall from an earlier peak within the same interval. The per-tick W3 peaks are recorded separately below.

| Layout | Elapsed year | Observed finite range (L) | Largest decline (L) | From tick → to tick | Observed area range (m²) | Largest area decline (m²) |
| --- | ---: | ---: | ---: | --- | ---: | ---: |
| W2 island | 1 | 814,875–2,015,250 | 0 | — | 25,310–28,343 | 0 |
| W2 island | 2 | 2,015,250–2,015,250 | 0 | — | 28,343–28,343 | 0 |
| W3 island | 1 | 812,786–6,974,744 | 17,431 | 23,769,000 → 25,662,000 | 25,310–39,359 | 56 |
| W3 island | 2 | 6,810,948–6,974,750 | 163,794 | 26,226,000 → 35,268,000 | 39,359–39,359 | 0 |
| W3 basins | 1 | 1,636–280,876 | 1,964 | 0 → 567,000 | 12.5–276.5 | 0 |
| W3 basins | 2 | 277,569–280,876 | 3,306 | 26,226,000 → 34,320,000 | 276.5–276.5 | 0 |

The summer and winter windows match the W2 climate verifier at year phases [0.125, 0.375) and [0.625, 0.875). The W3 seasonal change is finite volume at the closing boundary minus volume at the opening boundary. W2 peaks use its daily observations. The W3 rain totals include all admitted catchment rain in each window.

| Year and season | W2 island peak (L) | W3 island peak (L) | W3 island change (L) | W3 island rain (L) | W3 basins peak (L) | W3 basins change (L) | W3 basins rain (L) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 summer | 824,033 | 1,245,940 | +291,448 | 5,598,546 | 8,992 | +5,908 | 51,669.5 |
| 1 winter | 2,015,250 | 6,974,735 | +711,474 | 37,922,446 | 280,876 | +195,709 | 350,164 |
| 2 summer | 2,015,250 | 6,973,713 | -97,541 | 4,086,890 | 280,873 | -1,153 | 37,713 |
| 2 winter | 2,015,250 | 6,974,750 | -242 | 35,261,859 | 280,876 | -30 | 326,162.25 |

All 69,124 shared regional observations matched the W2 archive in day/year phase, clear and effective light, air temperature, humidity, natural rain, cloud, wind and seasonal condition. The retained W2 weather CSV has SHA-256 `211273153828d94054d3bc072c45729e0753e1e6f93574861a3692e95a9c2443`. The island's changed hydrograph follows the new ground catchment and transfer laws under that same weather.

### Where the water went

| Cumulative balance or closing stock (L) | W3 island | W3 basins |
| --- | ---: | ---: |
| Opening total | 6,370,705 | 21,825 |
| Admitted rain | 145,466,807 | 1,342,945.25 |
| Signed net spring release | 2,072,741,068.681 | -833,228.458 |
| Liquid export to sea | 2,189,391,328.211 | 0 |
| Groundwater export to sea | 102,523.528 | 0 |
| Open-water evaporation | 3,868,936.716 | 65,263.359 |
| Film evaporation | 358,811.934 | 1,465.652 |
| Soil evaporation | 10,180,427.467 | 70,391.524 |
| Plant uptake | 296.667 | 197.655 |
| Closing finite water | 6,974,164 | 280,812 |
| Closing film | 8,842.591 | 351.216 |
| Closing root-zone water | 4,028,561.529 | 36,262.39 |
| Closing groundwater | 9,664,688.038 | 76,797.996 |
| Closing transit and whole mL from credited fractions | 0 | 0 |
| Closing total | 20,676,256.158 | 394,223.602 |

Both runs had zero ordinary external input and zero sea release. Fixed surfaces excluded 85,711,433 L on the island and 11,614.75 L on basins from admission. Internal runoff totals were 92,489,295.46 and 426,988.381 L respectively. Water can cross more than one support. Internal runoff, infiltration, capillary return, drainage and seepage therefore stay outside the external sum. Negative net spring release on the basins layout records absorption at fixed sources. Final nutrient stocks were 7,989,760 and 10,014 units on island and basins respectively, after 2,000 and 168 units of uptake.

### Seasonal checkpoints and work

| Layout | Tick / event cursor | Canonical state SHA-256 |
| --- | ---: | --- |
| island | 19,883,743 / 120,186 | `d71154b0a64a1966a397840cf3c5230d2d95c39457cd8dfd09498cf412839954` |
| island | 51,840,000 / 292,198 | `25641d215c40bbbb5c50623722ddfa8963d1bcdc77164d1dc964d3f9e2e91b4e` |
| basins | 19,883,743 / 11,039 | `73ca805a4f00170b5def28bf13858c14748037565fff67ce83045be7948f5deb` |
| basins | 51,840,000 / 26,666 | `f10c1f5fcb88f0ffaa131d02c08bb838727820424664e32781e4b64be95ff4a2` |

**Island.** The stamped event stream SHA-256 was `61049159206d005d0c523a0189637c832c959cc9028b8aeb1085d99073910c52`. Continuous finite water peaked at 6,974,750 L on tick 22,289,000. Water covered up to 39,359 m² on tick 20,458,000. The maximum funded wait was 34 ticks. Per-tick peaks were 16,384 active patches, 8,192 route visits, 256 liquid writes and 25 charged chunks. Peak body count and exported chunks were 131 and 2,258.

**Basins.** The stamped event stream SHA-256 was `5e3728701f70697fce850eb6f617f3e739a01f0995bd6d7a36c4dfa638ee9da0`. Continuous finite water peaked at 280,876 L on tick 21,945,655. Water covered up to 276.5 m² on tick 20,062,500. The maximum funded wait was 0 ticks. Per-tick peaks were 96 active patches, 4,602 route visits, 7 liquid writes and 3 charged chunks. Peak body count and exported chunks were 6 and 6.

Both layouts retained standing water at the end. In the island's second summer, finite volume fell 97,541 L while ground-level footprint stayed constant. Recession reduced depth within occupied columns. Across both years the island exported 2,189,391,328.211 L of surface water to sea, exceeding net spring release by 116,650,259.530 L. Rain replenished the finite bodies, soil and aquifer while evaporation and coastal discharge continued. In the basins, absorption at the fixed sources plus atmospheric losses accounted for the water leaving the catchment.

The frozen island took 45 min 15 s against the 54-minute estimate. Its two checkpoints occupied 16,181,807 and 17,179,981 bytes. All 16,384 island soil patches were visited on each of the 17,280 scheduled exchanges, reaching 283,115,520 patch visits. This is the measured cost of the installed active world. The quiet-water fixture in Task 17 separately demonstrated zero field scans. The basins checkpoints occupied 202,372 and 210,403 bytes. Both matched the preliminary basins files byte for byte. The frozen island likewise reproduced the preliminary day-47 checkpoint and its binding sidecar.

The original Task 17 estimates remain above for comparison. Full per-season series, peak-to-trough ticks, independent balance checks and the chart are retained in `.data/w3.v1Q5xdMB/{season-*.json,two-year-water.png}`. The data cover these two layouts and this seed. The drainage, dry-floor, capacity and translation claims also have their own controlled fixtures.

### Default file checkpoint cadence

The installed island with all inhabitants ran for 6,000 staged ticks on an Apple M2 Pro using the file store and the runtime default of 10 ticks. The harness wrote the cold-start checkpoint and 600 periodic checkpoints, crossed two soil intervals, then reopened the journal and verified the latest checkpoint at tick 6,000. The Go benchmark cleaned up its temporary store. The wall timer ran unpaced and included the real file commits and syncs.

| Measured quantity | Result |
| --- | ---: |
| Tick throughput, excluding startup | 277.9 ticks/s |
| Tick p50 / p95 / maximum | 0.0058 / 35.490 / 65.225 ms |
| Mean checkpoint tick including serialization and commit | 35.834 ms |
| Mean file commit with checkpoint | 13.636 ms |
| Peak / final simulated 10 Hz backlog | 0 / 0 ms |
| Periodic checkpoint payload, 600 writes | 5,492,836,694 bytes |
| Final checkpoint | 10,543,843 bytes |
| Three retained checkpoint files / entire retained file store | 31,333,135 / 31,427,334 bytes |

At continuous 10 Hz the default writes 86,400 checkpoints per day. Extrapolating this early run's average payload of 9,154,728 bytes gives **0.791 decimal TB/day**. At the final checkpoint size it gives **0.911 TB/day**. At the earlier reviewed island day-47 and year-two sizes, 16,181,807 and 17,179,981 bytes, the corresponding projections are **1.398 and 1.484 TB/day**. These estimates count application-level serialized bytes. Actual device writes, filesystem compression, write amplification, PostgreSQL traffic and long-term disk wear were outside the measurement. The real temporary file writes above covered 600 simulated seconds.

A fresh W3 operator can set `SYMBIOS_CHECKPOINT_EVERY_TICKS` from 1 to 600. The default gives frequent quiet-world durability and short restart replay. At 600 the runtime writes 1,440 periodic checkpoints per day at 10 Hz. At the reviewed year-two snapshot size that projects to **24.74 decimal GB/day**, with up to 599 ticks to replay to the last durable event after restart. Both settings also checkpoint tick zero, retain the newest three files and preserve journaled events. See the [fresh-store command](../../../README.md#quickstart).

Repeat the default-cadence measurement with `go test ./internal/runtime -run '^$' -bench '^BenchmarkW3CatchmentStagedDefault$' -benchtime=6000x -count=1`. The preceding Task 17 run used 600 ticks and excluded the creature. The difference in runs includes both cadence and starting population.

## Post-review release measurements

On 12 December 2026 the frozen CLI from `35ec153` reran both seasonal single-arm experiments after the two simulation fixes. Both ran all 51,840,000 ticks with seed 20261207, the installed clock and natural weather. `d4deb76` is the reviewed combined implementation. The intervening changes affected the private view, tests, a file-store benchmark and operator documentation. Raw outputs and replay helpers are in `.data/w3-release.GEffro7u/`. The initial run above remains in `.data/w3.v1Q5xdMB/`.

| Layout | Day 47 finite L / m² | Final finite L / m² | Wall s | Simulation ticks/s | Peak RSS bytes | Retained result bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| island | 6,801,472 / 39,050.5 | 6,974,164 / 39,359 | 2,696.26 | 19,228 | 391,233,536 | 88,990,422 |
| basins | 219,185 / 259.25 | 280,812 / 276.5 | 39.13 | 1,326,153 | 34,799,616 | 28,241,794 |

| Single-arm case | Final canonical SHA-256 | Stamped event SHA-256 |
| --- | --- | --- |
| pulse | `fe0f2b6d961b7f018aaa5f15ce87d8749ab77cd605080bdcd121c25bf2bf89ec` | `50cf43a251b052c3d8fcb32ff2c59fceade5c65133bfc5556b1ed95bf183ae62` |
| flood | `7b17aa11f67dada23bbddad1a29a5d351a37e23fabc03f93c07c79d2a5bec54b` | `426062b51b88479c194eee9b63c8c84559489a77ee4b898543ad7739959db918` |
| building | `e2ccbceef6cbb0088558ec4ad64eb4f421bd39cdd12fda424d9fbca2ef92290d` | `951f590207d19fbafc711615a34895b7bab7befc788b7fc3a141b1edf4b561aa` |
| island | `25641d215c40bbbb5c50623722ddfa8963d1bcdc77164d1dc964d3f9e2e91b4e` | `61049159206d005d0c523a0189637c832c959cc9028b8aeb1085d99073910c52` |
| basins | `f10c1f5fcb88f0ffaa131d02c08bb838727820424664e32781e4b64be95ff4a2` | `5e3728701f70697fce850eb6f617f3e739a01f0995bd6d7a36c4dfa638ee9da0` |

An independent calculation from the four saved checkpoints closed the finite-liquid ledger, combined water stock in whole mL and remaining µL, and nutrients. The day-47 and final files also authenticated against their frozen inputs. Restoring all four with the combined implementation reproduced each reported canonical hash and event cursor. `checkpoint-audit-final.log` records the component sums, raw and input-bound SHA-256s. `checkpoint-restore-final.log` records the restored hashes. The eight seasonal CSV files and four checkpoints matched the initial acceptance files byte for byte. All 34,564 sampled water and nutrient balances closed. Maximum funded waits were 34 ticks on the island and zero in the basins. The 69,124 W2/W3 regional weather observations still matched. `two-year-water.png` and `season-{island,basins}.json` retain the fresh curves and peak-to-recession values.

The pre-optimization island also finished the full experiment in 10,106.08 s. Its seasonal CSVs, checkpoint bytes, input bindings, canonical hash and stamped digest matched the release evidence. Its raw data are in `.data/w3-island-preflight.JWeewfeq/`.

In the fresh northeast plant trial, suppressing only rain from tick 11,700,000 changed the berry bush at tick 12,081,000 from 597‰ condition under natural rain to 801‰ at the same light. The island and matched control reproduce all 171 control samples and the earlier plant trace. See `plant-trace.csv` and `raincontrol.csv` in the release output.

The default-cadence file benchmark at `cfa3dbf` measured 5,492,836,694 periodic payload bytes over 6,000 ticks with three retained checkpoints and zero 10 Hz backlog. A 40-tick repeat at `d4deb76` made five writes including tick zero and retained three checkpoint files totaling 23,695,933 bytes. The fresh day-47 and year-two checkpoint sizes reproduce the 1.398 and 1.484 decimal TB/day serialized-payload estimates for default 10-tick checkpoints at 10 Hz. The year-two size projects to 24.74 GB/day at 600 ticks. The reports are `.data/whole-fix-benchmark-default.log` and `.data/w3-release.GEffro7u/default-retention.log`. The estimates exclude device-level and PostgreSQL write traffic.
