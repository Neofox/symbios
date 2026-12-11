# W3 calibration

## Soil law 1

These are engineering choices for the first comparison runs. The small fixtures in [soil_test.go](../../../internal/world/soil_test.go) pin the coefficients and windows below. They use elapsed simulation milliseconds. They hold weather fixed for individual comparisons. The seeded weather law and its random streams stay unchanged.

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
