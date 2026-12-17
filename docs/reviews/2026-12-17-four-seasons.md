# W2.1 review · Four seasons

**Status · 17 December 2026.** The seasons lab passes its gate on the
local `four-seasons` branch at `dde3d67`. `verify-seasons` exits zero on
all five gate climates and on the held-out climate, which was run once
after the five had passed. Each run is three 60-day years with a hot dry
summer, a wet autumn, a snowy winter and a spring thaw. Snow lay and
melted, ponds and ground froze and thawed, broadleaf trees went bare and
leafed out, perennials slept through the frost and the annuals and
mushrooms came back. No perennial died of cold, and the water balance
closed at every check.

The phase is not done. Jérôme approved the look of a year in the private
viewer (section 6). The final whole-branch review found three Important
issues, now fixed (`d0a512a`, `dde3d67`, and `7b204d6` for the rulings
section), and its re-review is pending.
The rulings in section 7 await his sign-off. Merging, integration and
publication need his separate authorization.

**The installed island is unchanged.** Winter is switched off in its
bundle, so its weather and the [W6 trip](../superpowers/evidence/2026-12-17-w2-1/island.md)
behave exactly as on `main`. The island moves to four seasons in its
redesign.

**Start with an empty store.** [ADR 0022](../adr/0022-four-seasons.md)
pins protocol 9.1.0, block format 3 and checkpoint 18 with 17 sections.
All phases are zero at 100 ms per tick. In order, the laws and periods
in ticks are weather 2/3000, rain 3/5, soil 5/3000, liquids 9/5,
vegetation 4/3000, resources 1/1, workshop 1/1 and actions 8/1.

## 1. What changed

- **Climate law 2** draws each region's temperature and humidity from
  curves in the manifest: a mean, a seasonal and a daylight weight, and
  up to two yearly harmonics. The island keeps law 1's values as curves.
- **Snow, melt and frozen ground** (rain 3, soil 5). Precipitation at or
  below 0 °C falls as snow and lies on each bed. It melts above 0 °C by
  degree and sunlight. Deep snow insulates the soil. Frozen ground takes
  in no water.
- **Ice** (liquids 9, actions 8). A pond freezes after a set time below
  its threshold and thaws after a set time above. Water flows on under
  the ice, rain waits on it, and creatures walk on it.
- **Winter plants** (vegetation 4). Perennials go dormant in short, cool
  days and wake after warm soil. Deciduous crowns go bare while dormant.
  The mushroom needs no light. Seed on frozen ground cannot sprout.
- **Block format 3** publishes each body's frozen flag and a snow cover
  list, and hashes them with each plant's bare flag. Each
  `snow_cover_changed` moves the block summary's revision.
- **The seasons lab** (`worlds/seasonlab`), its independent check
  (`verify-seasons`) and the tools `climate`, `season-probe` and `traps`.

The rules, the lab values and why, the gate as encoded, and every
execution ruling with its cost if wrong are in
[ADR 0022](../adr/0022-four-seasons.md).

## 2. Five climates and a held-out one

| Seed | Record | `verify-seasons` | Final hash |
| --- | --- | --- | --- |
| 20261207 | 0, 256 s | 0, 10/10, with `-repeat`: 181/181 checkpoints equal | `f96c952a…b81cc` |
| 20261208 | 0, 265 s | 0, 10/10 | `5701a3d7…67f91` |
| 20261211 | 0, 259 s | 0, 10/10 | `cbaffb6f…401ed` |
| 20261219 | 0, 252 s | 0, 10/10 | `75e3b35e…3d3eb` |
| 20261220 | 0, 260 s | 0, 10/10 | `0c1a4d1b…f29ff` |
| 20261231, held out | 0, 242 s | 0, 10/10 | `800a783e…35598` |

Every run replayed all 180 days from their midnight checkpoints and
matched. These are the recordings made at `dde3d67`, after the
final-review fixes. Against the `a2085b8` recordings, the event digests
and every criterion file are byte-identical. Only bundles and state
hashes changed, so every figure below stands. The
[release evidence](../superpowers/evidence/2026-12-17-w2-1/release.md)
has the commands, the full hashes and digests, and every figure per seed.
[`gate.csv`](../superpowers/evidence/2026-12-17-w2-1/gate.csv) has them
as one table.

Over the six climates, years 2 and 3, per region:

- **Seasons.** Mean air 11.3–11.4 °C in spring, 24.7–24.9 °C in summer,
  10.1–10.3 °C in autumn and −3.4 to −3.2 °C in winter. Summer afternoons
  29.2–29.6 °C. Each winter had 14–15 days below 0 °C.
- **Precipitation.** Summer took at most 11.7% of the year, autumn at
  least 40.8% and the most of any season, and winter's was at least 91.0%
  snow. A pooled year brought 828–1,069 mm.
- **Snow and ice.** Snow covered at least 90% of open land on 15 winter
  days and was gone by spring day 7. All judged pools froze for 13–15
  winter days and were open by spring day 5. The ground froze on at least
  14 mornings and had thawed by spring day 7.
- **Summer drying.** The root zone of open land stayed in 200–900‰ on
  70.7–97.7% of summer bed-days, and below 200‰ on at most 2.9%.
- **Water.** All 25,921 balance checks closed. Soil water, groundwater and
  finite water moved less than 1% between the ends of years 2 and 3. No
  snow was left at the end of either summer.
- **Plants.** No gated loss. Every deciduous tree was bare by autumn's
  last day and in leaf by summer day 7. Every annual sprouted again each
  spring (at least twice per species and year), and mushrooms fruited on
  16–26 days each year.
- **Restart.** On 38–40 winter days per run, a restart from a midnight
  checkpoint holding snow, ice and dormant plants replayed the next day
  exactly.

**Thin margins.** The held-out seed's southwest summer took 11.7% of its
year against a 12% limit. Its southwest root zone was in band on 70.7% of
summer bed-days against 60%, the rest above 900‰. The autumn share fell
to 40.8% on seed 20261219 against 40%. Some annuals came back in year 3
with only two sprouts. Perennials creep onto the annual plots late in
year 3, so runs longer than 180 days may lose the annuals there.

**Reported, not gated.** Spring took 17.4–26.4% of the year and winter
18.4–27.6%. The snowpack at the end of winter swings with that winter's
snowfall, from −16.7% to +26.3% between years. Up to eight awake sprouts
per run starved outside winter, 21 of the 22 under shade. Annuals and
mushrooms die in the cold by design: 6–47 annuals and 0–2 mushrooms per
run. No plant died of heat.

## 3. The island preview

`island-seasons` puts the installed island's terrain, soils, openings and
species under the lab's climate and winter traits. One 60-day year of seed
20261207 recorded with exit zero in 918 s at `dde3d67`, 3.3 GB and 61
checkpoints, with the same events as at `a2085b8`. Its
report reads `passed: false` with no violation, only because the case is
designed for 180 days. Every annual and mushroom was gone by day 40,
before winter: 90 ended their annual life and 78 were waterlogged. It
was not checked. It is a starting point for the island redesign, along
with the 884 trapped columns and six trapped pools `worldlab traps` finds
on today's island.

## 4. Release checks

After the final-review fixes, `make test` exited zero at `dde3d67` with
573 contract, 63 Mind and 630 web tests, and the Postgres tests
**skipped**. The checks below were not run again.

All three ran on `a2085b8` with Go 1.27.4, Node 26.14.0 and pnpm 12.27.0
on darwin/arm64, through `rtk proxy`. Postgres was a disposable
PostgreSQL 18.7 cluster with `SYMBIOS_TEST_DATABASE_REQUIRED=1`, stopped
afterwards. No OpenAI key was set.

- **`make ci`** exited zero in 267 s. Generated drift, formatting, vet,
  `go test ./...` with the Postgres tests, typechecks, 568 contract,
  63 Mind and 627 web tests and the smoke test all passed. The Postgres
  packages and `cmd/worldlab` ran fresh. Eight unchanged Go packages,
  including `internal/world`, came from the Go test cache.
- **`make race`** exited zero in 186 s, with the store tests on Postgres.
- **`make smoke`** exited zero in 137 s with 51 checks, using the
  rule-based mind.
- **The wiki** built with `sh docs/wiki/run.sh build`.

## 5. Watch a year

Record seed 20261208 if it is not already on disk (about four minutes).
A recording made before `dde3d67` no longer opens:

```sh
go run ./cmd/worldlab vegetation -case seasons -seed 20261208 -out ~/symbios-lab/w21/fix/seasons-20261208
```

Start the lab server. It checks every daily checkpoint before it answers,
which takes about a minute and a half:

```sh
go run ./cmd/worldlab view -case seasons -arm single -seed 20261208 -results ~/symbios-lab/w21/fix/seasons-20261208/single
```

In another terminal, start the viewer:

```sh
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. Enter a tick
under **Go to tick**, then play. A lab day is 12 hours, so at **600×** it
takes 72 seconds and at **7200×** about six, if the server keeps up. A day starts at tick `day × 432,000`. These seeks are from
the recording's own midnight counts (`seasons-verify/repeat.csv`), in
year 2 and the spring of year 3. They are the same in the `dde3d67`
recording:

| Go to tick | Day | What to watch |
| --- | --- | --- |
| 42,336,000 | 98, autumn day 8 | The broadleaf trees drop their leaves. 165 plants are dormant by the next midnight. The pines stay green. |
| 44,496,000 | 103, autumn day 13 | The first snow. By the next midnight 1,410 beds are white, and 2,804 a day later. |
| 45,792,000 | 106, winter day 1 | The pond freezes. Two pools are frozen by the next midnight and all five by day 108. |
| 52,272,000 | 121, spring day 1 | The ice thaws during the day. |
| 54,000,000 | 125, spring day 5 | The snow melts away over three days. |
| 54,864,000 | 127, spring day 7 | The trees leaf out. 151 plants are dormant at midnight, 88 a day later and none by day 129. |

Look for snow lying on open ground, ice on the pond, bare broadleaf
crowns beside green pines, and the annual plots on the slope's top step
greening in spring.

## 6. Jérôme's viewer decision

On 17 December 2026 Jérôme watched a year of seasons in the lab viewer
and approved the look: "Looks good !"

That approves the look only. Merging still needs his separate approval,
and the rulings in section 7 still await his sign-off.

## 7. Rulings that need your approval

These rulings narrow or reinterpret the approved design. Each line gives
the ruling and its cost if it is wrong. The full text is in
[ADR 0022](../adr/0022-four-seasons.md#execution-rulings).

- **Starvation scope.** The gate fails on any cold or frost death of a
  perennial, on starvation while dormant, on any starvation on winter days
  45–59 and on starvation past the sprout stage. Awake sprouts that starve
  outside winter, nearly all under shade, are reported, not gated. *If
  wrong:* it narrows "No perennial dies of … starvation", which you
  approved.
- **The climate gate is the design's check table.** Spring and winter
  shares and the ramp ends ("about 4→16" and "16→4" °C) are reported, not
  gated. *If wrong:* the curves need a third harmonic, which is a contract
  change, and a refit.
- **Summer drying is pooled over years 2 and 3,** per region and seed, as
  the design states. Single years are reported. *If wrong:* single
  southwest years ran drier than the pooled figure on the bare slope during
  tuning (5.3–6.9% below 200‰ against 3.8–4.4% pooled).
- **Annual and mushroom cold deaths are reported, not gated.** The design
  says they die in the cold and come back from seed and spores. *If
  wrong:* nothing is lost, because their spring return is gated.
- **Snow-stock drift is judged at the end of summer** (days 89 and 149),
  where no snow may be left in either year. The end-of-winter snowpack
  follows that winter's snowfall and is reported. *If wrong:* a snowpack
  that grows with snowfall is bounded only by the spring-day-7 cover check.
- **Finite-water drift is judged at the end of winter** (day 179 against
  day 119), when the pools are frozen and full, so it cannot see drift
  during summer. *If wrong:* a slow summer drawdown of the pools over two
  years would go unnoticed.
- **The island precipitation figure is corrected.** The design said
  today's island gets about 1,100–1,170 mm a year. The climate tool
  measures 1,640–2,140 mm per region on seed 20261207. The 800–1,200 mm
  gate stays, so the lab is drier than today's island. *If wrong:* raise
  the humidity mean and refit, which worsens spring waterlogging.
- **Frozen-seed germination (vegetation law 4).** In a world with winter,
  a seed lot on frozen ground gains no suitable time and cannot sprout,
  because frozen ground takes in no water. *If wrong:* nothing changes on
  the island, and lab sprouts come a few days later.
- **Creatures can still draw and drink water through ice** until the mind
  phase. `drawLitre` (`internal/world/water_action.go:72`) has no frozen
  check, and water is still conserved. *If wrong:* a mind could drink from
  a frozen pond.

## 8. Deferred minors

None of these affects the gate. They are carried to the final review and
the island redesign.

**Kernel and checkpoint**

- A crafted CRC-valid checkpoint can wrap a run delta in the fields
  section and panic instead of refusing (`ckpt_fields.go`, also the older
  `bedColumns`).
- The checkpoint corruption test for a repeated run now fails at the snow
  runs, not the trailing-bytes check. Re-target it.
- Winter inertness rests on empty snow, not on `winter.enabled`. A
  restore could reject snow when winter is off.
- Held rain on a frozen pool arrives one water step (500 ms) after the
  thaw. Unsupported runoff into a frozen pool is held, and supported
  runoff enters at once.
- Ice relocation ignores reachability. Manhattan ties by ascending y can
  pick a cave cell under a pond. With no standable target, a creature can
  stay unsupported and a deferred thaw repeats a whole-volume search.
- `refreshIce` re-derives every ice bit on each cell batch while a pool
  is frozen. `stepIce` overwrites `indexUpdates`.
- Dormancy has no hysteresis between waking and re-entering.
- The bundle does not cross-check dormancy traits (a frost limit below
  the wake threshold, dormancy only for perennials, deciduous without
  dormancy).
- A dormant plant still takes the unsupported response. Its flood harm
  waits until it wakes, while its flood clock runs.
- `stepDormancy`'s result is discarded. Two dormancy tests change compiled
  species through the shared pointer.

**Tests**

- Melt runoff on the kernel path, the dusting boundary, soil evaporation
  with winter off and the sun term's size are not covered.
- `initIce` is untested. No ice event goes through runtime stamping,
  replay and the stream. Restore does not test ice on sea, spring and
  non-water entries.
- No step-driven test pins the soil exchange order for the frozen-seed
  rule. One dormancy check cannot fail when the warm time is banked.
- `verify-seasons`: autumn below 40% and autumn not the wettest are not
  tested apart. The spring, autumn and winter bands are not failed one by
  one. Empty totals, the spring day-15 germination boundary and ungated
  perennial deaths are not tested.

**`verify-seasons`**

- A water row's pass cell ignores days with no step. A missing owner or
  species is skipped in a gated loss path instead of failing.
- Runs longer than three years are partly unjudged.
- A death's class uses the previous soil step's dormant flag and stage. The
  recording keeps no state at the step of death (the plant is gone from the
  records), so a plant that changed stage or woke in that very step is
  judged by the state it left: a window of one soil step, documented in
  `seasonProbe.recordLoss`.
- A failed day replay does not say why. The afternoon window
  (12:00–18:00) and the spring and summer day offsets are undocumented.
- Dead code (`seasonProbe.cadence`, the frost branch), progress lines in
  scheduler order, `summary.json` naming the `-repeat` path, and a partial
  `seasons-verify/` left behind on a write failure.
- `verify-vegetation` stops at its matrix stage on `seasons`, which has a
  single arm. `verify-seasons` is the gate.

**Viewer**

- Bare trees, the snow tint and flakes, and ice footing were checked by
  eye only in Jérôme's viewing (section 6). Their Vitest cases pass.
- The Task 5 codec tests and the Task 8 viewer follow-up tests were
  written with the code, not run red first.

## 9. Reproduce

The [release evidence](../superpowers/evidence/2026-12-17-w2-1/release.md#commands)
has the exact commands. In short:

```sh
go build -o /tmp/worldlab ./cmd/worldlab
/tmp/worldlab vegetation -case seasons -seed 20261208 -out <new dir>
/tmp/worldlab verify-seasons -out <dir>
```

Only a zero exit counts. A second recording of the same seed can be
compared with `verify-seasons -out <dir> -repeat <second dir>`.
