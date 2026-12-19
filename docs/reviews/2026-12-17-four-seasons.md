# W2.1 review · Four seasons

**Status · 18 December 2026. W2.1 is complete.** The seasons lab passes
its gate on the `four-seasons` branch at `e994245`. `verify-seasons`
exits zero on all five gate climates and on the held-out climate, which
was run once after the five had passed. Each run is three 60-day years
with a hot dry summer, a wet autumn, a snowy winter and a spring thaw.
Snow lay and melted, ponds and ground froze and thawed, broadleaf trees
went bare and leafed out, perennials slept through the frost and the
annuals and mushrooms came back. No perennial died of cold, and the water
balance closed at every check.

Jérôme approved the look of a year in the private viewer (section 6). The
final whole-branch review found three Important issues. The fix wave
closed them (`d0a512a`, `dde3d67` and `7b204d6`), and the scoped re-review
found nothing new. On 17 December Jérôme signed off the rulings in
section 7 and asked for the last known issues to be fixed before the merge
to `main`. Three cleanup passes did that (section 8), and every run was
recorded and checked again after them, with the same figures.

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
| 20261207 | 0, 236 s | 0, 10/10, with `-repeat`: 181/181 checkpoints equal | `5e72d2c2…4e2704` |
| 20261208 | 0, 245 s | 0, 10/10 | `3053b03e…b7483b` |
| 20261211 | 0, 240 s | 0, 10/10 | `9b11dead…31e7d4` |
| 20261219 | 0, 237 s | 0, 10/10 | `07e529f4…88dfe8` |
| 20261220 | 0, 243 s | 0, 10/10 | `c7534d73…d2059c` |
| 20261231, held out | 0, 242 s | 0, 10/10 | `690b6220…52f363` |

Every run replayed all 180 days from their midnight checkpoints and
matched. These are the recordings made at `e994245`, after the cleanup
(section 8). Against the `dde3d67` recordings, every criterion file is
byte-identical except the renamed plants row and the hash columns of
`repeat.csv`, so every figure below stands. Each run has 7 to 15 more
events from the first freeze on, which moves the event digests and state
hashes. That is consistent with snow cover events for the frozen ponds;
the recordings keep only an event digest, so the events were not decoded.
The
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
checkpoints, with the same events as at `a2085b8`. It was not recorded
again after the cleanup, which changed winter behaviour (the dormant flood
clock, snow on ponds, ice footing), so its figures may move. Its
report reads `passed: false` with no violation, only because the case is
designed for 180 days. Every annual and mushroom was gone by day 40,
before winter: 90 ended their annual life and 78 were waterlogged. It
was not checked. It is a starting point for the island redesign, along
with the 884 trapped columns and six trapped pools `worldlab traps` finds
on today's island.

## 4. Release checks

**After the cleanup, at `e994245`.**

- `make test` exited zero in 139 s with 573 contract, 63 Mind and 638
  web tests, and the Postgres tests were **skipped**.
- The installed island is unchanged. Its one-year weather CSV is still
  byte-identical to `main`'s. The crops walk log is byte-identical to the
  `dde3d67` one, with the same bundle, opening fingerprint
  `7151226c4d8ae6a6`, events and final state. All 80 files of the
  re-recorded W6 trip are byte-identical to the `dde3d67` trip, and
  `verify-workshop` exited zero. No world, asset or fixture file changed
  in the cleanup. [Island evidence](../superpowers/evidence/2026-12-17-w2-1/island.md)
- `make race` exited zero at `e994245` (pass A2). `make ci` with Postgres
  and `make smoke` last ran at `7b204d6`, both exit zero, and `make smoke`
  again at pass A's `67d3e19`. They were not run at `e994245`.

**Earlier.** After the final-review fixes, `make test` exited zero at
`dde3d67` with 573 contract, 63 Mind and 630 web tests, and the Postgres
tests **skipped**. The checks below ran on `a2085b8` with Go 1.27.4,
Node 26.14.0 and pnpm 12.27.0 on darwin/arm64, through `rtk proxy`.
Postgres was a disposable PostgreSQL 18.7 cluster with
`SYMBIOS_TEST_DATABASE_REQUIRED=1`, stopped afterwards. No OpenAI key was
set.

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

*Note, 19 December 2026:* the recording named below was deleted on
19 December to free disk space. Regenerate it with the command shown,
from a checkout of `e994245`; the island redesign changed the laws since.

Record seed 20261208 if it is not already on disk (about four minutes).
A recording made before `dde3d67` does not open. One made at `dde3d67`
still opens, but it lacks the snow that frozen ponds now show:

```sh
go run ./cmd/worldlab vegetation -case seasons -seed 20261208 -out ~/symbios-lab/w21/rel-20261208
```

Start the lab server. It checks every daily checkpoint before it answers,
which takes about a minute and a half:

```sh
go run ./cmd/worldlab view -case seasons -arm single -seed 20261208 -results ~/symbios-lab/w21/rel-20261208/single
```

In another terminal, start the viewer:

```sh
pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open `http://127.0.0.1:5174/?stream=lab&quality=balanced`. Enter a tick
under **Go to tick**, then play. A lab day is 12 hours, so at **600×** it
takes 72 seconds and at **7200×** about six, if the server keeps up. A day starts at tick `day × 432,000`. These seeks are from
the recording's own midnight counts (`seasons-verify/repeat.csv`), in
year 2 and the spring of year 3. They are the same in the `dde3d67` and
`e994245` recordings:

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

Later that day he signed off the rulings in section 7 ("Yes that's good")
and asked for the last issues to be fixed, the docs and wiki updated and
the branch merged and pushed to `main`.

## 7. Rulings Jérôme signed off

These rulings narrow or reinterpret the approved design. Each line gives
the ruling and its cost if it is wrong. Jérôme signed them off on
17 December 2026. The full text is in
[ADR 0022](../adr/0022-four-seasons.md#execution-rulings).

- **Starvation scope.** The gate fails on any cold death of a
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

## 8. Cleanup after the sign-off

After Jérôme's sign-off, three passes fixed the known issues the final
review and its re-review had left as minors (`b7d1fb5` to `e994245`).
Pass A had its own independent review, and a short follow-up (A2) took
eight of that review's twelve minor findings.

**Pass A: kernel and runtime** (`b7d1fb5`, `d18f638`, `ef8703e`, and A2
`e994245`)

- **Checkpoints.** A crafted checkpoint can no longer wrap a run delta in
  the fields section into a panic; it is refused. A bundle without winter
  refuses snow, ice and winter traits, so a winterless save can never hold
  them. A checkpoint is refused while a dug-away snowy patch is still
  unpublished.
- **Ice footing.** Feet never stand inside ice. A creature wading in a pool
  that freezes is lifted onto the ice. The move off thawing ice prefers the
  nearest cell at or above the ice's layer, so a cave under a pond no
  longer beats its shore. A creature whose ice drops a layer takes the
  lowered ice before any cell below it. With nowhere off the ice, the pool
  stays frozen and the search waits a day, and the creature is never left
  unsupported. The search no longer allocates memory for each cell it
  visits.
- **Snow.** A frozen pond shows the snow it holds. A dig that takes the
  last support of a snowy patch sends that patch at level 0.
- **Plants.** A dormant plant's flood clock pauses. The bundle refuses
  dormancy on an annual, a frost limit at or above the wake temperature,
  `deciduous` without dormancy and bare shade without `deciduous`.
- **Liquids.** A water step's page count now includes the pages its ice
  rebuilt.
- **Tests.** Winter runs through the runtime: two freezes, a thaw, snow at
  every level, a restore in mid-winter and the stream. New tests cover
  ponds frozen at the start, ice restores on the sea, a spring and slurry,
  snow holding seeds through the soil step, melt runoff through the kernel,
  the snow dusting that stops evaporation, and soil evaporation with winter
  off.
- **Docs.** The runtime's commit comment, ADR 0012's pointers to ADR 0022,
  the block summary's schema text and the smoke check's revision rule.

**Pass B: the viewer's snow** (`eeb00d1`)

- Snow tints only the top faces the kernel covers. Cave floors, roofed beds
  and beds under water stay bare.
- Snow on a frozen pond whitens its ice, half at level 1 and fully at
  level 2.

**Pass C: `verify-seasons`** (`57dc1bf`)

- A loss with no owner or species fails instead of being skipped. The
  water row counts days without a soil step. Runs longer than three years
  and seasons shorter than eight days are refused.
- A day replay that fails says why. The afternoon window (12:00 to before
  18:00) and the one-step window in which a death is classed are
  documented.
- The dead code is gone, including the frost branch, so the plants row now
  reads "perennial cold deaths". Progress prints in day order,
  `summary.json` names only the repeat directory's base name, and a failed
  write leaves nothing behind.
- New tests fail each criterion's paths one by one.

**Rulings made during the cleanup.** These came after Jérôme's sign-off.
Each gives its cost if wrong, and ADR 0022 records them.

- **The runoff hold was reverted, so frozen pools keep two runoff paths.**
  Pass A held all runoff on a frozen pool until the thaw. On seed 20261208
  the pool then held 43 m³ at the first thaw, against 2.5 m³ without the
  hold. The thaw delivered it within 45 simulated minutes, the lab lost all
  its finite water, and four criteria failed. Runoff offered from a bed
  beside a frozen pool enters at once, as before. *If wrong:* winter runoff
  raises a frozen pool under its ice. A capped hold is in ADR 0022's Open
  list.
- **Snow on ice is all transit.** The snow a frozen pool shows is
  everything it holds until the thaw, including rain and runoff that met it
  with no bed beneath. *If wrong:* a pond that took winter rain shows snow.
- **Smaller rulings.** The cover level can trail a freeze or thaw by one
  soil interval. A dormant plant whose ground is dug away still dies. Held
  credits reach a pool one water step after its thaw. Moves off the ice
  write only the position, with no event. The viewer whitens a whole frozen
  body from the patch under its anchor. There is no hysteresis between
  waking and dormancy (at most two leaf flips per plant-year were seen).

**Re-verified.** Every gate seed, the repeat and the held-out seed were
recorded again at `e994245` (section 2). Every criterion file is
byte-identical to the `dde3d67` recordings, except the renamed plants row
and the hash columns of `repeat.csv`. Each run has 7 to 15 more events
from the first winter's freeze on, consistent with snow cover events for
the frozen ponds (the recordings keep only an event digest). Those events
move the event digests and state hashes. The installed
island is unchanged (section 4).

## 9. Deferred minors

None of these affects the gate. Items fixed in the cleanup are marked.

**Kernel and checkpoint**

- *Fixed (A1).* A crafted CRC-valid checkpoint could wrap a run delta in
  the fields section and panic instead of refusing.
- *Fixed (A1).* The checkpoint corruption test for a repeated run failed
  at the snow runs, not the run decoder.
- *Fixed (A2).* Winter inertness rested on empty snow. A restore on a
  winterless bundle now refuses snow, ice and winter traits.
- *Ruled.* Held rain on a frozen pool arrives one water step (500 ms)
  after the thaw. Runoff into a frozen pool takes two paths (section 8).
- *Partly fixed (A3, A2).* The move off ice prefers the shore's layer, a
  creature is never left unsupported, and a failed search waits a day.
  It still does not check that the creature can walk anywhere from there.
- *Fixed (A4).* `stepIce` overwrote the page count. `refreshIce` still
  re-derives every ice bit while a pool is frozen, about 33 µs at island
  scale.
- *Open.* Dormancy has no hysteresis between waking and re-entering.
- *Fixed (A6).* The bundle did not cross-check dormancy traits.
- *Fixed (A6).* A dormant plant's flood clock ran. It now pauses. The
  unsupported response stays, by ruling.
- *Fixed (A6).* `stepDormancy`'s result was discarded, and two dormancy
  tests changed compiled species through the shared pointer.
- *Open.* Creatures can still draw and drink water through ice (section 7).

**Tests**

- *Fixed (A7).* Melt runoff on the kernel path, the dusting boundary, soil
  evaporation with winter off and the sun term's size were not covered.
- *Fixed (A7).* `initIce` was untested, no ice event went through runtime
  stamping, replay and the stream, and restore did not test ice on the sea,
  a spring or other liquids.
- *Fixed (A7).* No step-driven test pinned the soil exchange order for the
  frozen-seed rule, and one dormancy check could not fail.
- *Fixed (C4).* `verify-seasons` did not test the autumn rules apart, each
  season's band, empty totals, the spring day-15 germination boundary or
  ungated perennial deaths.
- *Open (pass A review).* `holdsSnow` is tested through its snow-bed branch
  only. The winterless plants subtest checks the writer, not a restore. A
  dig's level-0 snow event is not run through the runtime's stamping and
  replay.

**`verify-seasons`**

- *Fixed (C1).* A water row's pass cell ignored days with no step, and a
  missing owner or species was skipped in a gated loss path.
- *Fixed (C1).* Runs longer than three years were partly unjudged. They
  are now refused.
- *Documented (C2).* A death's class uses the previous soil step's dormant
  flag and stage. The recording keeps no state at the step of death (the
  plant is gone from the records), so a plant that changed stage or woke in
  that very step is judged by the state it left: a window of one soil step,
  documented in `seasonProbe.recordLoss`.
- *Fixed (C2).* A failed day replay did not say why. The afternoon window
  and the season day offsets were undocumented.
- *Fixed (C3).* Dead code (`seasonProbe.cadence`, the frost branch),
  progress lines in scheduler order, `summary.json` naming the `-repeat`
  path, and a partial `seasons-verify/` left behind on a write failure.
- *Open, by ruling.* `verify-vegetation` stops at its matrix stage on
  `seasons`, which has a single arm. `verify-seasons` is the gate.

**Viewer**

- Bare trees, snow and ice footing were checked by eye in Jérôme's viewing
  (section 6). Pass B's changes to the snow look have Vitest cases but were
  not viewed in a browser.
- The Task 5 codec tests and the Task 8 viewer follow-up tests were
  written with the code, not run red first.

## 10. Reproduce

The [release evidence](../superpowers/evidence/2026-12-17-w2-1/release.md#commands)
has the exact commands. In short:

```sh
go build -o /tmp/worldlab ./cmd/worldlab
/tmp/worldlab vegetation -case seasons -seed 20261208 -out <new dir>
/tmp/worldlab verify-seasons -out <dir>
```

Only a zero exit counts. A second recording of the same seed can be
compared with `verify-seasons -out <dir> -repeat <second dir>`.
