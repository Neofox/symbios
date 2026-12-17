# W2.1 release runs · 17 December 2026

**`verify-seasons` exits zero on all five gate climates and on the
held-out climate.** A second recording of seed 20261207 matches the first
at every one of its 181 checkpoints.

Branch `four-seasons`, Go 1.27.4 darwin/arm64. Protocol 9.1.0, block
format 3, checkpoint 18. The schedule is weather 2, rain 3, soil 5,
liquids 9, vegetation 4, resources 1, workshop 1 and actions 8
([ADR 0022](../../../adr/0022-four-seasons.md#versions)). The recordings
stay out of the repository, under `~/symbios-lab/w21/fix/`. Each is
1.5–1.6 GB with 181 daily checkpoints.

**Re-recorded after the final review.** Everything here was first recorded
at `a2085b8`. The final-review fixes then changed identity, not
dynamics:

- `d0a512a` stamps each `snow_cover_changed` seq as the block summary's
  revision, and `State.Hash` includes that revision.
- `dde3d67` hashes each plant's bare flag in the world fingerprint, and
  each seed's bundle hashes its start world.

So every run was recorded again at `dde3d67`, the held-out seed included,
once. Against `a2085b8`, every event digest, every criterion CSV and
`repeat.csv` without its hash columns are byte-identical on all six seeds.
So are `actions.jsonl`, `budgets.csv`, `causes.csv`, `lineage.jsonl`,
`occupancy.csv`, `owners.csv`, `population.csv`, `transfers.csv` and
`samples.jsonl`. Only bundles, final hashes, run digests and checkpoint
hashes changed. Nothing was tuned. The tables below give the `dde3d67`
values. The figures are unchanged.

[`gate.csv`](gate.csv) holds every per-seed figure below, one column per
seed. It was summarised from each run's `single/seasons-verify/` CSVs.

## Commands

One binary, built at a clean `dde3d67`, ran everything:

```sh
go build -o ~/symbios-lab/w21/fix/worldlab-dde3d67 ./cmd/worldlab
wl=~/symbios-lab/w21/fix/worldlab-dde3d67
```

The six gate recordings ran in parallel, beside the W6 trip. Each exited
zero in 252–265 s of wall time, at 295,000–310,000 ticks per second:

```sh
for s in 20261207 20261208 20261211 20261219 20261220; do
  $wl vegetation -case seasons -seed $s -out ~/symbios-lab/w21/fix/seasons-$s &
done
$wl vegetation -case seasons -seed 20261207 -out ~/symbios-lab/w21/fix/seasons-20261207-repeat &
wait
```

The checks then ran one after another. Each exited zero in 25–27 s:

```sh
$wl verify-seasons -out ~/symbios-lab/w21/fix/seasons-20261207 -repeat ~/symbios-lab/w21/fix/seasons-20261207-repeat
for s in 20261208 20261211 20261219 20261220; do
  $wl verify-seasons -out ~/symbios-lab/w21/fix/seasons-$s
done
```

Only after five zero exits did the held-out seed run, once at this
commit. The recording exited zero in 242 s and the check exited zero in
27 s:

```sh
$wl vegetation -case seasons -seed 20261231 -out ~/symbios-lab/w21/fix/seasons-20261231
$wl verify-seasons -out ~/symbios-lab/w21/fix/seasons-20261231
```

Nothing was tuned before or after it.

## Identities

| Seed | Final hash | Run digest | Event digest (`events.sha256`) |
| --- | --- | --- | --- |
| 20261207 | `f96c952a1d7cb75caf5b70e6ea3c791dccd7fc8d07e86f812e54baf4741b81cc` | `eb955b62…13e673` | `0313cd9a…2bc5` |
| 20261207 repeat | `f96c952a1d7cb75caf5b70e6ea3c791dccd7fc8d07e86f812e54baf4741b81cc` | `eb955b62…13e673` | `0313cd9a…2bc5` |
| 20261208 | `5701a3d7c67f918b5c6dc6377c3f01b22eed5867a10973e9132279ec65d67f91` | `cb3f3d5e…fc651f` | `aa2246de…adfc` |
| 20261211 | `cbaffb6f32e2e31e21159a8afc7384cf91129e95ff8951beb9c6b32bbb1401ed` | `34be46bf…c41395` | `fa6662cd…a6ddf` |
| 20261219 | `75e3b35e1c6f9d10ee22eb5f408fcf069f6a1fbac2c5bbe6eaec6ee7d313d3eb` | `cf36bd84…f24ad1` | `4294eab9…e8760` |
| 20261220 | `0c1a4d1b4648ffa1cda80cf53ab367f7a8842e42c059e0d28472caf62e0f29ff` | `31dd060f…54706e` | `15f6618e…2ceb` |
| 20261231 (held out) | `800a783e41f21380135b1e04155789db30dcdd20393e048e5b64d6327c735598` | `48939ee3…8ebb21` | `e98cd561…08bd6` |

Each seed has its own bundle, because the manifest carries the seed.

**Against earlier recordings.** At `a2085b8` the final hashes were
`ff81fe30…8d85e`, `a156b4cd…90e42`, `94f87420…b405a`, `d21594d6…7a8c8`,
`b67ad7cf…def449` and `4b5d13f6…170a3d`, in the order above. The event
digests are unchanged. Before that, the five gate seeds were recorded at
`d38b24e` and checked at `1cdf1e2`, with the `a2085b8` final hashes and
the same criterion CSVs.

## Results

Years 2 and 3 (days 60–179) are judged per region, pooled where
[ADR 0022](../../../adr/0022-four-seasons.md#the-gate) says so. A range
spans the four weather regions.

| Measure | 20261207 | 20261208 | 20261211 | 20261219 | 20261220 | 20261231 held out |
| --- | --- | --- | --- | --- | --- | --- |
| `verify-seasons` exit, criteria | 0, 10/10 | 0, 10/10 | 0, 10/10 | 0, 10/10 | 0, 10/10 | 0, 10/10 |
| Spring / summer / autumn mean, °C | 11.3–11.4 / 24.8–24.9 / 10.2–10.3 | 11.3–11.4 / 24.8–24.9 / 10.1–10.3 | 11.3 / 24.8–24.9 / 10.2–10.3 | 11.3–11.4 / 24.8–24.9 / 10.1–10.3 | 11.3–11.4 / 24.8–24.9 / 10.1–10.3 | 11.3–11.4 / 24.7–24.9 / 10.2–10.3 |
| Winter mean, °C | −3.3 to −3.2 | −3.3 to −3.2 | −3.3 to −3.2 | −3.4 to −3.2 | −3.4 to −3.2 | −3.3 to −3.2 |
| Summer afternoons, °C | 29.2–29.4 | 29.2–29.3 | 29.2–29.5 | 29.3–29.6 | 29.2–29.5 | 29.2–29.4 |
| Winter days below 0 °C, per region and winter | 14–15 | 14–15 | 15 | 15 | 14–15 | 14–15 |
| Summer share, highest region | 8.4% | 11.7% | 8.4% | 8.8% | 8.8% | 11.7% |
| Autumn share, lowest region | 47.5% | 44.3% | 45.0% | 40.8% | 47.0% | 46.4% |
| Winter snow share, lowest region | 94.3% | 93.9% | 91.2% | 92.7% | 95.4% | 91.0% |
| Snow ≥ 90% cover, fewest winter days; still covered on spring day 7 | 15; 0.0% | 15; 0.0% | 15; 0.0% | 15; 0.0% | 15; 0.0% | 15; 0.0% |
| Judged pools (years 2+3); frozen winter days; frozen on spring day 5 | 5+5; 13–14; 0 | 5+5; 13–14; 0 | 5+5; 13–14; 0 | 5+5; 13–14; 0 | 5+5; 13–14; 0 | 5+5; 13–15; 0 |
| Frozen-ground mornings, fewest; frozen on spring day 7 | 14; 0.0% | 14; 0.0% | 14; 0.0% | 14; 0.0% | 14; 0.0% | 14; 0.0% |
| Summer root zone in 200–900‰, lowest region | 87.3% | 90.8% | 80.9% | 97.7% | 89.6% | 70.7% |
| Below 200‰, worst region | 2.9% SW | 1.9% SW | 0.1% SW | 0.7% NW | 2.2% SW | 0.0% |
| Balance checks, unbalanced | 25,921, 0 | 25,921, 0 | 25,921, 0 | 25,921, 0 | 25,921, 0 | 25,921, 0 |
| Soil / groundwater / finite water, day 179 against day 119 | +0.5% / −0.1% / 0.0% | +0.2% / +0.1% / 0.0% | −0.6% / 0.0% / 0.0% | −0.2% / 0.0% / 0.0% | −0.2% / 0.0% / 0.0% | 0.0% / +0.1% / 0.0% |
| Snow at the end of days 89 and 149 | 0 and 0 mL | 0 and 0 | 0 and 0 | 0 and 0 | 0 and 0 | 0 and 0 |
| Gated plant losses | 0 | 0 | 0 | 0 | 0 | 0 |
| Deciduous bare on day 44 (years 2, 3) | 23/23, 28/28 | 28/28, 32/32 | 25/25, 28/28 | 13/13, 25/25 | 31/31, 36/36 | 21/21, 26/26 |
| Deciduous leafed on day 22 (years 2, 3) | 16/16, 28/28 | 15/15, 26/26 | 17/17, 24/24 | 11/11, 18/18 | 21/21, 27/27 | 15/15, 20/20 |
| Fewest spring germinations of one annual (years 2, 3) | 5, 2 | 3, 3 | 3, 2 | 4, 2 | 4, 3 | 3, 3 |
| Days with a fruiting mushroom (years 1/2/3) | 17/26/26 | 22/26/26 | 20/24/22 | 16/22/24 | 17/26/24 | 20/22/24 |
| Day replays matched | 180/180 | 180/180 | 180/180 | 180/180 | 180/180 | 180/180 |
| Winter midnights with snow, a frozen pool and a dormant plant that replay to the next midnight | 38 | 39 | 39 | 39 | 39 | 40 |

With `-repeat`, all 181 checkpoints of the two 20261207 recordings matched
on tick, hash and cursor.

**Reported, not gated:**

| Measure | 20261207 | 20261208 | 20261211 | 20261219 | 20261220 | 20261231 |
| --- | --- | --- | --- | --- | --- | --- |
| Spring share | 18.0–23.9% | 17.8–21.3% | 17.4–23.3% | 20.8–26.4% | 18.3–24.6% | 18.9–23.4% |
| Winter share | 20.1–23.0% | 24.2–27.5% | 19.6–25.7% | 21.3–27.6% | 19.5–22.2% | 18.4–24.7% |
| Annual precipitation, years 2–3 pooled, mm | 846–900 | 855–1,010 | 838–1,000 | 860–1,005 | 884–1,069 | 828–1,030 |
| Annual precipitation, single years, mm | 761–997 | 798–1,011 | 732–1,113 | 780–1,099 | 840–1,105 | 805–1,084 |
| Snow at the end of winter, day 179 against day 119 | +26.3% | −3.0% | −12.5% | +26.3% | +25.9% | −16.7% |
| Awake sprouts starved outside winter | 4 | 8 | 4 | 0 | 3 | 3 |
| Annual / mushroom cold deaths | 45 / 1 | 47 / 0 | 17 / 0 | 35 / 2 | 6 / 0 | 24 / 0 |
| Heat deaths | 0 | 0 | 0 | 0 | 0 | 0 |
| Most leaf flips of one plant (years 1/2/3) | 1/2/2 | 1/2/2 | 1/2/2 | 1/2/2 | 1/2/2 | 1/2/2 |

Of the 22 sprouts that starved outside winter, 21 were limited by shade.
The other, a berry on 20261207, had limit `none` and light 233‰.

## The held-out climate

Seed 20261231 passes every criterion. Its thinnest margins:

- summer is 11.7% of the year in the southwest, against at most 12%;
- the southwest's summer root zone is in band on 70.7% of bed-days, against
  at least 60%. The rest is above 900‰, not below 200‰. This summer was
  wetter than the gate seeds', whose lowest region was at 80.9%.

## The island preview

`island-seasons` puts the installed island under the seasons lab's climate
and winter, with the lab's winter traits and seed life matched to the
island's species by name. It keeps the island's own terrain, soils,
openings and species list. It is a preview for the island redesign and is
not gated.

One 60-day year of seed 20261207 was recorded:

```sh
$wl vegetation -case island-seasons -seed 20261207 -ticks 25920000 -out ~/symbios-lab/w21/fix/island-seasons-20261207
```

At `dde3d67` it exited zero in 918 s (483 MB peak memory), while the
held-out seed and the island weather year ran beside it. It wrote 61
daily checkpoints, 3.3 GB in all. Its final hash is
`2d523bc2fae37ce872b23d04ad5eafcf67993747f48a65c715a970fbf3fbe8f8`. At
`a2085b8`, recorded alone, it took 938 s and its final hash was
`a623c965…365ec1`. Its event digest, population, causes, lineage and
budgets are byte-identical between the two. The
report reads `passed: false` with no violation, because the case's design
length is 180 days and this run stopped at 60. Its plants went from 1,268
on day 0 to 5,531 on day 60, mostly new shrubs and pines. Every annual and
mushroom was gone by day 40, before winter. Of their 172 losses, 90 ended
an annual life, 78 were waterlogged, 3 were drought and 1, a carrot on
day 2, was cold. Nothing else was measured,
and `verify-seasons` was not run on it.

To watch it:

```sh
go run ./cmd/worldlab view -case island-seasons -arm single -seed 20261207 -results ~/symbios-lab/w21/fix/island-seasons-20261207/single
```

The server opened it at `dde3d67` after 22 s: `/v1/lab/start` listed 61
checkpoints up to tick 25,920,000 under protocol 9.1.0. It was not viewed
in a browser.

## Seeking a year in the viewer

`go run ./cmd/worldlab view -case seasons -arm single -seed 20261208
-results ~/symbios-lab/w21/fix/seasons-20261208/single` was ready after
89 s at `dde3d67` (on port 8097), while it checked every checkpoint.
`/v1/lab/start` listed 181 checkpoints up to tick 77,760,000 under
protocol 9.1.0. The `a2085b8` recording does not open at `dde3d67`: the
server stops with "vegetation experiment identity mismatch", because the
bundle changed. The form without `-arm` and
`-seed` stops with "unknown vegetation case or arm".

Days start at tick `day × 432,000`. These are the midnight counts of the
20261208 recording (`single/seasons-verify/repeat.csv`) over year 2 and the
spring of year 3. They are the same at `dde3d67`:

| Day | Season day | Tick | What the midnight counts show |
| --- | --- | --- | --- |
| 98 | autumn 8 | 42,336,000 | No dormant plants yet. By the next midnight 165 perennials are dormant, and the deciduous ones among them are bare. |
| 103 | autumn 13 | 44,496,000 | No snow yet. By the next midnight 1,410 open beds hold snow, and 2,804 a day later. |
| 106 | winter 1 | 45,792,000 | No frozen pool yet. Two are frozen by the next midnight and all five by day 108. |
| 121 | spring 1 | 52,272,000 | Five frozen pools. All are open by the next midnight. |
| 125 | spring 5 | 54,000,000 | 2,804 snowy beds. Then 2,178, 672 and none by day 128. |
| 127 | spring 7 | 54,864,000 | 151 dormant plants. Then 88, and none by day 129: the trees leaf out. |

## CI, race and smoke

At `dde3d67`, after the final-review fixes, `make test` exited zero in
131 s with 573 contract, 63 Mind and 630 web tests. The Postgres tests
were **skipped**, because no `SYMBIOS_TEST_DATABASE_URL` was set. `make ci`,
`make race` and `make smoke` were not run again. The table below is from
`a2085b8`.

Run once at `a2085b8`, after every recorder had exited, against a disposable
PostgreSQL 18.7 cluster with `SYMBIOS_TEST_DATABASE_REQUIRED=1` and no
OpenAI key:

| Command | Exit | Wall | Notes |
| --- | --- | --- | --- |
| `make ci` | 0 | 267 s | Postgres store, runtime and `cmd/runtime` tests ran. 568 contract, 63 Mind and 627 web tests. Smoke passed. Eight unchanged Go packages came from the test cache. |
| `make race` | 0 | 186 s | Store race tests on Postgres. |
| `make smoke` | 0 | 137 s | 51 checks, rule-based mind. |
| `sh docs/wiki/run.sh build` | 0 | 7 s | VitePress 1.6.4. |
