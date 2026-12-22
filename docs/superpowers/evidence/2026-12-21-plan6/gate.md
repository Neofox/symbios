# Block world plan 6: the eight gates · 22 December 2026

The gates of the
[design](../../specs/2026-12-21-block-world-6-buildings-design.md#gates), by
its own numbers. Only a zero exit counts. A failed criterion is reported,
not loosened.

**Status: merged on 23 December 2026, and every gate has passed.** Jérôme
approved the merge on 22 December, once the open checks had passed, and on
23 December asked for every finished piece to go into `main` as it was done.
At that moment the full suite of 177 rows was still running. It ended four
hours later: 176 rows passed, and the one failure is the control that must
fail.

| # | Gate | State |
| - | - | - |
| 1 | [Template tests](#gates-1-to-3-tests) | **Passed,** last at `96fc296`, with gate 6 |
| 2 | [Brush and palette tests](#gates-1-to-3-tests) | **Passed,** last at `96fc296`, with gate 6 |
| 3 | [Walking and action tests](#gates-1-to-3-tests) | **Passed,** last at `96fc296`, with gate 6 |
| 4 | [The home trip](#gate-4-the-home-trip) | **Passed** at `5f922d1`, and again at the gate commit in the full suite: `verify-home` exit 0 |
| 5 | [Re-runs on the new island](#gate-5-re-runs-on-the-new-island) | **Passed.** The five climates, the repeat, scarcity, the workshop trip and the full suite |
| 6 | [Repository checks](#gate-6-repository-checks) | **Passed** |
| 7 | [The look](#gate-7-the-look) | **Passed.** Approved on 22 December, and again after the animations and without the cutaway |
| 8 | [Performance on this machine](#gate-8-performance-on-this-machine) | **Measured.** Nothing is more than 20% slower than `main`; the largest slowdown is the idle tick, +13%. Reported, not blocking |

## What is being judged

| Identity | Value |
| - | - |
| Gate commit | `03d5b9c` for the island and scarcity runs. The fixes after the final review changed the viewer and two World Lab checks (`cover` and `verify-home`), but nothing in `internal/` outside its tests, `worlds/`, `assets/runtime/`, `contracts/v1/` or `generated/`. So those runs stay valid. The full suite ran from the fixed commit, `9358007` |
| Protocol, checkpoint, block format | 9.4.0, 19, 3 |
| Schedule | weather 2, rain 3, soil 6, liquids 10, vegetation 5, resources 1, workshop 1, actions 9 |
| Navigation rules | `symbios-navigation-v3` |
| Island export | `0a934a588af3a329` |
| Bundle | `3c1a27ee48b9bf6b15f97a07ceafa28f4f06fe1baa1d1a131ba341235fd27035` |
| `worldlab` binary (SHA-256) | Island and scarcity runs: `75c1c599…1638`, built at `03d5b9c`. Full suite: `16ad5f49…95b7`, built at `9358007` |

**The cheap screen came first.** At `b262abc` the suite, limited to ten
island days a run, exited 0. It ran 145 rows, not all 177: 26 rows passed, 118 were too short to
judge, and the one failure is the control that must fail (the irrigation
case with its dig removed). A 30-day island run also exited 0. These are
screens, not gates. They were not repeated after the creature's asset
changed. The kernel reads only footprints from the asset catalog, and the
home and workshop trips kept every event.

## Gates 1 to 3: tests

```sh
pnpm --filter @symbios/web test     # gates 1 and 2
go test -count=1 -run 'TestLadder|TestPickUp|TestWalkingWithoutLadders|TestIslandOpeningObjects|TestWatchtower|TestEveryReasonCodeIsReachable' ./internal/world   # gate 3
```

| Gate | What the design asks | Tests |
| - | - | - |
| 1 | Stepped roof with a one-block overhang, corner posts, top plate, axis-aligned blocks, clear doorway, door ratio 1.2–1.4 | `cottage.test.ts`, `templates.test.ts`, `furniture-assets.test.ts`. The door is 2.8125 m to the creature's 2.0625 m, a ratio of 1.36 |
| 2 | 2–4 colours a pattern, a repeat of 3–8 blocks, anchored to world coordinates, ends that differ in hue | `mesher.test.ts` |
| 3 | The door, the ladder cases, digging and building from a ladder, an interrupted climb, picking up each object and digging under it, refusals, determinism, restore, every new refusal reason | `ladder_test.go`, `pick_up_test.go`, `island_objects_test.go`, `reasons_test.go` |

**Last recorded run.** All passed in the checks at `5f922d1`: the Go tests,
and 591 contract, 63 Mind and 803 web tests. On the merge `03d5b9c` the web
tests (809), typecheck, `make check-gen` and the Go tests under `internal`
and `cmd/runtime` passed again, and so did those under `cmd/worldlab`, in a
separate run. The Postgres tests were **skipped** both times.

## Gate 4: the home trip

**Passed** at `5f922d1`, on the animations' branch before its merge. The
[record](home.md) has every command, check and identity. The merge
`03d5b9c` added only viewer files, so the bundle and the trip's inputs are
the same. The full suite recorded and checked the trip again at the gate
commit, `9358007`: 8 milestones, 11 windows, cursor 540, `verify-home` exit 0.

```sh
go run ./cmd/worldlab home -seed 20261207 -commands docs/superpowers/evidence/2026-12-21-plan6/home-commands.jsonl -out <new dir>
go run ./cmd/worldlab verify-home -out <dir>
```

- `verify-home` exited 0: `verified 8 home milestones from spawn, 11
  windows, cursor=540 hash=16c0af7e…f0bc`.
- 92 commands run from spawn to tick 40,987. All 1,800 cells of the
  cottage's box end as they opened.
- The World Lab recording also replays cold and from its checkpoints.
- Six negative controls fail, each naming its milestone. The sixth came with
  the final review: ladders that start on the tower's own wall no longer count
  as a climb from the ground. The frozen trip records the same bytes and
  verifies with the same hashes under the stricter check.

## Gate 5: re-runs on the new island

### Three years on five climates

```sh
worldlab vegetation -case island -seed <climate> -out <dir>   # five climates, and 20261207 twice
worldlab verify-island -out <dir>
worldlab verify-island -out <20261207> -repeat <second 20261207>
```

| Climate | Recording | `verify-island` | Final hash |
| - | - | - | - |
| 20261207 | Exit 0 | Exit 0, 8 of 8 criteria | `06315d9d…c997` |
| 20261207, repeat | Exit 0 | Equal on all 181 checkpoints | `06315d9d…c997` |
| 20261208 | Exit 0 | Exit 0, 8 of 8 criteria | `4a19eb80…23d2` |
| 20261211 | Exit 0 | Exit 0, 8 of 8 criteria | `39bd3a97…87f4` |
| 20261219 | Exit 0 | Exit 0, 8 of 8 criteria | `72be094c…a96b` |
| 20261220 | Exit 0 | Exit 0, 8 of 8 criteria | `ebcb08da…151d` |

The held-out climate 20261231 is not part of this gate. It was used once,
for the [previous island](../2026-12-18-island/gate.md#held-out-climate-20261231).

The thinnest value over the five climates, beside the previous island's.
[`gate_margins.py`](../2026-12-18-island/gate_margins.py) prints them from
the files `verify-island` writes. Its full output for this island is
[margins.txt](margins.txt); the recordings are deleted.

Criterion 1 is now judged by the changed trap screen
([ADR 0025](../../../adr/0025-buildings-ladders-pick-up.md#known-limits)).

| Criterion | Limit | Previous island | This island |
| - | - | - | - |
| 1 Trapped columns and pools | 0 | 0 | 0 |
| 2 Temperature and precipitation rows failing | 0 | 0 | 0 |
| 3 Fewest living plants plus seeds on a daily sample | > 0 | 6 oak | 6 oak |
| 3 Fewest living perennials at a year's end | > 0 | 11 oak | 11 oak (20261219) |
| 4 Fewest spring germinations, years 2–3 | > 0 | 23 carrot | 22 carrot (20261220) |
| 4 Fewest soil steps with a fruiting plant | > 0 | 412 carrot | 845 carrot (20261207) |
| 5 Gated winter deaths | 0 | 0 | 0 |
| 6 Lowest perennial adults, day 179 ÷ day 119 | ≥ 0.5 | 0.73 berry | 0.72 berry (20261208) |
| 6 Shortest spread of a spring's germinations | ≥ 30 m | 94.4 m | 94.4 m |
| 7 Most flooded beds on a sample | ≤ 1% | 2 of 157,512 | 2 of 157,586 |
| 7 Longest flooded run (samples, four a day) | ≤ 15 days | 4 | 4 |
| 8 Soil water per region, year means | ±10% | +9.0% | +9.1% (20261208, northwest) |
| 8 Groundwater per region, year means | ±10% | +5.1% | +5.1% (20261220, southeast) |
| 8 Soil nutrients | ±10% | −0.7% | −0.6% |
| 8 Pond, lake and sea levels, year means | ±50 mm | +0 | +0 |
| 9 Repeat of 20261207 | every checkpoint | 181 of 181 | 181 of 181 |

Reported, not gated: summer drying, which failed in every region of the
previous island (up to 19.4% of open bed-days against under 5%):
it fails again
in every region, at 6.4% to 19.5%.

### The other re-runs

| Run | Command | Result |
| - | - | - |
| Workshop trip | `worldlab workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out <dir>`, then `worldlab verify-workshop -out <dir>` | **Passed** at `5f922d1`, exit 0: 14 chains, 68 windows, cursor 14,759, closing state `0f584ede…fdad`. **Passed** again in the full suite at `9358007`, with the same closing state |
| Scarcity, twice | `worldlab geology -case scarcity -seed 20261207`, the two logs compared with `cmp` | **Passed** at `03d5b9c`: both exit 0, identical logs |
| Full suite, 177 rows | `worldlab suite -profile full -workers 7 -out <dir>` | **Passed** at `9358007`, exit 0: all 177 rows complete, 176 passed and the no-dig control failed, as it must |

- **The full suite** ran from 00:28 to 05:21 on 23 December on an Apple M2 Pro
  with 16 GB: 4 h 54 min with seven workers, at most 3.0 GB of memory, while
  other work shared the machine. In 46 rows a second run or a replay also gave
  the same result. The other 131 have no repeat of their own, and the report
  says `untested` for them. Its `suite.json` has SHA-256
  `710893b94fcc7ff64ac95778ac33ac8cb172429ca758db275b89ed9e840bfd57`. The
  recordings (8.5 GB) are deleted.
- **It covers plan 6 only.** The recipes, animals and felt that followed on
  23 December changed the bundle after it. Both trips were verified again on
  each of those, and the climate rows leave animals out.
- **The workshop trip was not scouted again.** Its 298 commands and its end
  tick, 7,215,708, are the 19 December trip's. It has 184 more events than
  on the old island. All are block changes from water flow; the 894 action
  events are identical ([trip](../2026-12-15-w6/trip.md)).
- **Scarcity cannot see the ruins.** Its trial runs on a separate small
  plot. The [stone census](stone-census.json) counts the island instead
  ([script](_census/stone-census.ts)):
  exposed stone blocks plus the yield of loose rocks, by distance from the
  cottage door. It is a report, not a criterion.

  | Distance | Before | After |
  | - | -: | -: |
  | 0–16 m | 0 | 32 |
  | 16–32 m | 111 | 111 |
  | 32–64 m | 1,939 | 1,981 |
  | 64–128 m | 30,039 | 30,438 |
  | 128 m and beyond | 1,577 | 2,049 |

## Gate 6: repository checks

| Command | On the final commit | Last recorded run |
| - | - | - |
| `make test` | Exit 0 at `96fc296`, Postgres cases skipped there. The later code changes, up to `52adf53`, are in the viewer and one benchmark: all 866 web tests and typecheck pass there | Exit 0 at `9b4b89b`, before the animations. Its parts passed again at `5f922d1` |
| `make smoke` | Exit 0 at `41e2b8b` | Exit 0 at `3c27721` |
| `make race` | Exit 0 at `41e2b8b`, its Postgres cases skipped | None before |
| `make db-test` with `SYMBIOS_TEST_DATABASE_REQUIRED=1` | Exit 0 at `41e2b8b`, against a local Postgres, nothing skipped | None before. Every earlier run skipped the Postgres tests |

## Gate 7: the look

- **Approved on 22 December**, on the first captures: "looks good, but if
  you have ways to improve it you can go for it". Four small improvements
  followed ([look](look.md)).
- **The cutaway is gone.** Jérôme turned down the level slice, then the
  round hole in two versions, and on 22 December decided on none: "I dont
  like much the look of the cut to see the creature... I think its more fun
  to just have to look for it where it is hidding". A house now hides the
  creature.
- **The creature also got a bed pose and eleven new clips,** which he asked
  for.
- Captures of the final branch: `captures/final/` and `captures/animations/`
  ([look](look.md#final-captures-22-december-2026)).
- **The final look is approved.** Asked on 22 December, with `4fc8762` in the
  viewer, whether anything else should change before the merge, Jérôme
  answered: "no thats great!". This is not the approval to merge.

## Gate 8: performance on this machine

**Measured on 23 December:** nothing runs more than 20% slower than on
`main`. An Apple M2 Pro with 16 GiB measured `main` (`571a476`) and the
branch (`9358007`) in alternating rounds.
[Method, every number and the raw output](perf-branch.md). The first
computer's `main` numbers ([perf-main.md](perf-main.md)) are not compared
with these.

```sh
go test -run '^$' -bench 'IdleTick|Admission' ./internal/runtime      # six alternating rounds of each command
go test -run '^$' -bench 'IslandIndexBuild|RouteSpawnToOak|NavigationSnapshot|ObserveSight|IslandLiquidStep/spill' ./internal/world
go test -run '^$' -bench 'IslandLiquidStep/rest' -benchtime 10000x ./internal/world
worldlab vegetation -case island -seed 20261207 -ticks 864000 -out <new dir>      # three times; median
```

Frame and GPU times come from `window.symbios.scene.metrics` in the Ardia
browser, on the soak's page. `soak.ts` itself starts its own Chrome.

| Measure | `main` | Branch | Change |
| - | -: | -: | -: |
| Cold load | 340 ms | 307 ms | −9.7% |
| Island headless, ticks per second | 39,362 | 38,179 | −3.0% |
| GPU p50, island view | 4.57 ms | 4.54 ms | −0.7% |
| GPU p50, map view | 4.14 ms | 4.09 ms | −1.2% |
| IslandIndexBuild | 47.07 ms | 47.12 ms | +0.1% |
| RouteSpawnToOak | 304,437 ns | 316,103 ns | +3.8% |
| NavigationSnapshot | 15,371 ns | 8,503 ns | −44.7% |
| ObserveSight, spawn | 493,812 ns | 521,210 ns | +5.5% |
| IslandLiquidStep, spill | 65,301 ns | 68,616 ns | +5.1% |
| IslandLiquidStep, rest (`-benchtime 10000x`) | 14,826 ns | 14,984 ns | +1.1% |
| IdleTick, no checkpoint | 8,126 ns | 9,166 ns | +12.8% |
| Admission, new | 73,620 ns | 74,752 ns | +1.5% |

- **The idle tick is really slower:** the cottage opens with seven placed
  objects where the cabin was one entity. It costs about 1 µs of a 100 ms
  tick.
- **One reading crossed the line and did not hold up.** The median CPU time
  of a frame in the cottage view came out 36% higher. Recording every frame
  showed the average is the same: 1.80 ms against 1.85 ms on `main`
  ([why](perf-branch.md#the-cottages-cpu-time)).

**Known already:**

- **The rest benchmark fails on `main`** at its default length: "the island
  moved at rest". Nothing drifts: the island opens in freezing air, and its
  pools freeze after 43,200 steps, six hours. The benchmark is fixed on this
  branch and stays short of that. The row above uses 10,000 steps on both.
- **Ladder rules read every placed object** on some digs, placements and
  pick-ups. That is cheap with today's few objects and grows with them. At
  the ladder commit RouteSpawnToOak was 5.5% and NavigationSnapshot 2.6%
  slower than the commit before it.
- **The soak's fourth view was the cabin** and is now the cottage, so that
  view has no like-for-like baseline.
