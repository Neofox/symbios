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
