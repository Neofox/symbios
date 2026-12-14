# Two years of scarcity · 14 December 2026

One mature oak survived both years. The walker gathered 80 twigs, including 20 grown and gathered in year two. **116 of 120 daily attempts found no twigs.** Four iron ore came from two separate veins. The first cut stayed empty through the second trip and the end of the trial.

## Fixed demonstration

The [runner](../../../../cmd/worldlab/scarcity.go) used the installed island's clock, weather, soil, vegetation, inventory and action rules. Seed 20261207. Each 43,200,000 ms day took 432,000 steps of 100 ms. Two 60-day years took 51,840,000 ticks.

The 32³ volume starts at (−8, −2, −8) m. A stone ridge at y=11 covers x=4…27, z=12…21. Rain can drain onto the lower bedrock. A 4×4 peat bed covers x,z=12…15 at y=12. Its sole founder is the island's old oak, `ent_000011`, rooted at (14,12,14). Two pairs of granite caps at y=12, z=20 are the only eligible hosts. Geology seed 20261214 generated two exposed two-cell iron veins at depth zero before bundle creation. No forced rain, external supplies, compost, test refills or changes to ecological laws.

### Design pilots, excluded from the pair

On a flat stone floor at y=4 the oak died from flooding at tick 7,833,000. The first pilot runner later dereferenced the absent owner. A diagnostic rerun recorded the mortality transfer. The corrected runner records loss, continues logging attempts and fails the survival check. Flat loam and a wider peat patch also flooded, killing the oak at ticks 7,863,000 and 9,912,000. Raising just the peat one cell delayed flood mortality to tick 18,783,000. Providing drainage below the whole ridge allowed survival in two pilot geometries. The rectangular ridge above was fixed for both measured runs. This is a demonstration on one selected terrain and weather history. It does not measure survival rates, succession, sustainable yield or W4 basin acceptance.

## Mineral trips

Each dig used the preceding tick's observation from the adjacent approach. Each resulting block edit changed iron ore to air and credited one iron ore to the walker.

| Year | Target (x,y,z) | Sighting | Submit | Complete | Iron held |
| --- | --- | ---: | ---: | ---: | ---: |
| 1 | 5,12,20 | 500 | 501 | 585 | 1 |
| 1 | 6,12,20 | 600 | 601 | 685 | 2 |
| 2 | 25,12,20 | 25,920,500 | 25,920,501 | 25,920,585 | 3 |
| 2 | 26,12,20 | 25,920,600 | 25,920,601 | 25,920,685 | 4 |

The walker reached (5,12,18) at tick 39 and (25,12,18) at 25,920,081. It returned to (10,12,14) at 839 and 25,920,881. Decoded volumes at ticks 800 and 25,920,000 contained only the east pair, with air at both west cells. At 25,920,800 and close all four cells were air. No mineral scenery was present.

## Paid renewal

[Every attempt and refusal](scarcity.csv) targets `material.twig` at the same owner with a limit of 20. Attempt 1 started at tick 1,501. Attempts followed one day apart. Each confirmed shortage required a prior successful withdrawal, zero primary stock, an eligible stage, sight, reach, space for 20 and a `depleted` refusal. This yield has no structural reserve. Attempts 61…87 all failed before the year-two recovery.

The transfer journal and exact named stock were read every tick. One plant owned the entire prepaid crop pool. Entering fruiting required paying the full profile cost less retained products. The first payment included the whole crop. Each later payment credited retained stock of 22 mass and 7 nutrients. Every successful command had a correlated inventory increase of 20 and an equal owner debit, with 40 mass and 20 nutrients transferred from crop to harvest. The three opening berries and two carrot seeds remained untouched.

| Attempt | Source of 20 twigs | Stem to crop, mass / nutrients | Harvest tick | Held after |
| ---: | --- | ---: | ---: | ---: |
| 1 | Opening stock | Prepaid | 1,521 | 20 |
| 15 | Tick 5,646,000 | 76 / 34 | 6,049,521 | 40 |
| 60 | Tick 25,206,000 | 54 / 27 | 25,489,521 | 60 |
| 88 | Tick 37,356,000 | 54 / 27 | 37,585,521 | 80 |

### Stocks and cumulative flows

Pairs give mass / nutrients. Live stock includes the crop. Respiration and decomposition are mass. Soil columns count nutrients. All three scans had one live plant, no viable seed stock, no excavation or seed exports and zero mass, nutrient and water residuals.

| Tick | Live | Crop | Litter | Produced | Respired | Decomposed | Harvested | Soil | Uptake | Returned |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 168 / 52 | 40 / 20 | 0 / 0 | 0 | 0 | 0 | 0 / 0 | 1,200 | 0 | 0 |
| 25,920,000 | 613 / 27 | 36 / 14 | 0 / 1 | 639 | 60 | 14 | 120 / 60 | 1,164 | 49 | 13 |
| 51,840,000 | 1,130 / 44 | 22 / 7 | 0 / 2 | 1,284 | 120 | 42 | 160 / 80 | 1,126 | 108 | 34 |

## Repeat and replay

Both commands exited zero. The complete logs matched byte for byte, including all 128 commands, outcomes, balances and digests. In each run the checkpoint at tick 25,920,505, cursor 14,024, resumed during the first east dig. Both continuations matched through final cursor 28,801, including event order, state hash, deposits and inventory. Event digests hash newline-delimited generated encodings with wall time zeroed.

```sh
rtk proxy go run ./cmd/worldlab geology -case scarcity -seed 20261207 > .data/w5/t8-repeat1.log 2>&1
rtk proxy go run ./cmd/worldlab geology -case scarcity -seed 20261207 > .data/w5/t8-repeat2.log 2>&1
rtk proxy cmp .data/w5/t8-repeat1.log .data/w5/t8-repeat2.log
rtk proxy shasum -a 256 .data/w5/t8-repeat{1,2}.log
```

| Measure | Value |
| --- | --- |
| Bundle | `b97350a9abc920f67bcebfc498232a3dde0f8e02c22b9593ebc3e67125d0a076` |
| Opening and closing fingerprints | `7a5ba7ee89c92700` → `d2a2e5228d7263a3` |
| Both complete logs, SHA-256 | `cd33c638ad3265606c5aef52a3b847f7a65ace0040fa773914599acb3fa28522` |
| All events | `e9eb7231a6d9ddf7dbfaf1b122c23a400648cb2a9e5b58853794656bd7aedf14` |
| Events after checkpoint | `0ffac98f5846c0ef04858fd3f486e4ccd45adfa9b881b0d0a5976c8a4da1a9cd` |
| Closing state | `b3f85e1318adfde9eb9e86f338a99294971aca11fd088448c60519de86093d0c` |
