# What survives without a creature?

The [opening harvest](walk.md) works. **None of the four crops persisted.** All four produced a second generation, but by day 74 the last living plant and the last seed were gone. W6 can demonstrate its chains by gathering early. A creature arriving late cannot count on finding these wild stands.

The installed seed is 20261207. One island day lasts 432,000 ticks. The [daily counts](crop-days.csv) cover day 0 through day 180. Each cell below gives **living plants / seeds in the ground**. Living includes sprouts, young, mature and fruiting plants. It excludes withered stems and seeds. The original island had none of these species.

| Species | Opening | Year 1 · day 60 | Year 2 · day 120 | Year 3 · day 180 |
| --- | ---: | ---: | ---: | ---: |
| Flax | 9 / 0 | 0 / 40 | 0 / 0 | 0 / 0 |
| Wheat | 11 / 0 | 0 / 47 | 0 / 0 | 0 / 0 |
| Herb | 8 / 0 | 0 / 42 | 0 / 0 | 0 / 0 |
| Mushroom | 4 / 0 | 1 / 7 | 0 / 0 | 0 / 0 |

## Where the plants went

All 32 founders opened in fruit and finished their annual cycle at tick 864,000, two days later. The last ingredient in the separate walk arrived at tick 2,031. The table uses the sum of `count` by species and cause in `causes.csv`. Each released seed either germinated or expired. Deaths balance the founders plus germinations.

| Species | Seeds released | Germinated | Expired | Completed annual cycle | Waterlogged | Cold | Drought | Shade |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Flax | 96 | 38 | 58 | 24 | 23 | 0 | 0 | 0 |
| Wheat | 112 | 44 | 68 | 28 | 27 | 0 | 0 | 0 |
| Herb | 92 | 35 | 57 | 23 | 20 | 0 | 0 | 0 |
| Mushroom | 28 | 12 | 16 | 7 | 0 | 7 | 1 | 1 |

Waterlogging killed 70 descendants across the fields and meadow. Seven mushrooms died of cold. The last mushroom, `scn_007371`, died of shade at tick 31,899,000 on (250, 19, 314), away from the four starting cells. These are the causes recorded by the simulation. One weather seed cannot establish how another layout or climate would behave.

## The mushroom edge

The four [founders](viewer.md) sat on y = 19 at x = 249 and 255, z = 315 and 317. The opening noon test found one mature crown, `scn_001151`, and light of 192 per mille at each site. The mushroom range is 30–500. The existing tree provided that margin without moving the forest or changing the light requirements.

A separate geometry check used the daily owners from day 0 through day 60. For each support, count individual owners with positive shade whose crown extends higher than the two-layer mushroom and covers the support within its squared radius. Require the tree's bed to be exposed. The regional canopy statistic combines trees of one species, so it cannot answer this question. The original tree covered every site on all 61 mornings. A second crown, `scn_004568`, covered (255, 19, 317) on mornings 56–60. The other three sites retained one crown throughout those samples.

To check actual light, we sampled the same four locations at each of the first 60 noons on a separate checkpoint 15 replay with a restart every morning. At the original height of two layers, 236 of 240 readings were in range (64–414 per mille). The southeast site had zero light at noon on days 56–59. These are fixed-site measurements, even after the founders die. They describe the available habitat, not the exposure of every descendant.

## Paired study

Run each case separately with the pinned tools. Use a clean worktree of `c2e5c7d` for the original W5 island and `5308ca8` for the planted revision. Both use format 14. The planted trial began during the export step. Its manifest, entities, asset manifest and compressed export matched the committed version byte for byte. The subsequent changes in the trial code only added the command-driven walk. Keep the ignored output in its own worktree and use that same checkout to verify it.

```sh
rtk proxy mkdir -p .data/pre-w6
GOMAXPROCS=1 rtk proxy go run ./cmd/worldlab vegetation -case forest-island -seed 20261207 -out .data/pre-w6/forest
rtk proxy go run ./cmd/worldlab verify-vegetation -out .data/pre-w6/forest -csv .data/pre-w6/forest.csv
```

The forest case removes the creature, keeps the other entities and supplies no commands. Its Lab bundle ID can differ from the ingredient walk. Only the bundle ID and actions law changed between the input documents. The two 64-cell comparison regions were identical. Each trial ran 77,760,000 ticks. The independent checker read all 181 daily states and compared the population and resource ledgers before applying the forest criteria. The CSV has one row for each day, region and species, including day zero.

For each crop and day, filter `forest.csv` to `global` for `living`, `seeds` and cumulative `births`. Join `forest/single/population.csv` on tick and species for `fruiting`. Cross-check living counts against the sum of the four living stages and bank counts against the seed stage. The population file records each species every 3,000 ticks, including samples between mornings.

| Forest-island result | Original · `c2e5c7d` | Planted · `5308ca8` |
| --- | ---: | ---: |
| Independent verifier exit | 0 · pass | 0 · pass |
| Daily metric rows | 4,887 | 7,059 |
| Living plants at opening | 1,236 | 1,268 |
| Day 60 | 4,852 | 4,758 |
| Day 120 | 6,690 | 6,606 |
| Day 180 | 6,762 | 6,746 |

Both forests passed the existing [succession and coexistence checks](../../../../cmd/worldlab/vegetation_verify_gates.go). Those checks can pass while individual species disappear. The wider W4 gate stays open. No threshold, ecology law or earlier evidence changed.

## Identifying the runs

These are the input, run, event and state digests and file hashes for the archived runs. The daily state digest uses each `tick,hash,eventCursor` in order with decimal numbers and one LF per row, including the last. Checkpoint file digests are format-specific.

| SHA-256 | Original | Planted |
| --- | --- | --- |
| Lab bundle | `1fe9481c51e73f92198231b31a10688f26ba56ab509ee81a6590075c3d59c830` | `5b4dc473ac7cf823bd88209102df49f423d9c569c6f2b8be1fded468ff6e3095` |
| Inputs | `09b26256875e22826fdb75e7e454bde53c0d9df0396b0863244b4176e2ae59b6` | `2cdd024826fb55b66941e2523026e7974bd80f1048816d5a9220f8f82f0b652f` |
| Run | `e37d3578844f99632fcf49bc9c5e6c286844391e4d34744a944a547c8090e594` | `7a0e4275e36a223cdd33293cc3ccc078e30524e8ae022731f5335f9e5068909d` |
| Events | `278f40c0d258093a8698ad912dabceff63a83cdc6bc6afdacb5b14037cb26427` | `47ae6a716d1e2cb0242dd8a1050f6c9fde58fb466088a49411e0ec88e93b6a32` |
| State on day 180 | `efdd43c80c7fcab29732ac9371a33a2cb3dc9635944de4fb67fec96e2b2f6129` | `b34cee94fbd5def34059e2bbb23aaf28275a45e582a7ec09d57c4816a2ab9e32` |
| Daily states and cursors | `e53e8f634a0082d702fb26b372e53492063f5db2a9c6ff5eaf3ac234b9cb8045` | `e01d6830627123dd829054c156c09e95ecfe4bb3b29077bd35deee1dbb2c1148` |
| Checkpoint index | `4e3e4dc3cba91b50b2bc38a3f51ed82880ce047f5537ff881d7df92642af9ab5` | `ee1cf699f9647e56baf47bb28c1195f040ccbd7929e710eeb0796d89dd22118e` |
| Global and regional counts | `f979f72b1111fcaa78aaea5e38a7055d3407b2d6bf0bc7380fffb2d861e1ee16` | `bb5b75353b6dfac2d30f3e1dcc8b61592d84380582cb3b4e263098648443645f` |
| Verifier CSV | `692c93d6674c9bde651dd80d66b7abf8b7964d8a2ba0e3108f9a8f5c9c12c36d` | `f17471597743fd4e7f0d709bcb3141ce2f00716e60fce3621a4aaed11f450fed` |
