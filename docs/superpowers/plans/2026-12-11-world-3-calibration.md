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
