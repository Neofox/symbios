# Plan 6 gate 8 baselines from `main`

Recorded on 21 December 2026 (02:31–02:43 UTC) before any plan 6 code landed. Gate 8 compares against these numbers, so rerun its measurements with the same commands, on the same machine, under the same conditions.

## Source and machine

- **Commit:** `571a476` (`block-world-6` was equal to `main`) plus this commit's `soak.ts` edit, which leaves Go untouched. The task brief named `main` `4d231fe`. `git diff --stat 4d231fe 571a476` shows only the plan and the design document changed (2 files, 639 insertions, 1 deletion), so the code is the same.
- **Machine:** `sysctl -n machdep.cpu.brand_string hw.memsize` printed `Apple M1 Max` and `34359738368` (32 GiB). The machine has 10 cores and runs macOS 27.0.1 (26A434). The display's refresh rate was not queried, but the soak's interval p50 of 8.3 ms points to 120 Hz.
- **Toolchain:** Go 1.27.4 darwin/arm64, Node 26.14.0, pnpm 12.27.0, Vite 8.4.1, playwright-core 1.65.2 and Chrome 159.0.8154.112.
- **Load:** the machine was not idle. A browser (Dia, about 27–34 % CPU across its helpers), the cmux terminal (7–10 %) and the Claude CLI (8–12 %) kept running. The 1-minute load average was 2.1–3.9 during the runs (2.79 before the runtime benchmarks, 3.77 before the world benchmarks, 3.54 / 2.72 / 2.50 before the three worldlab runs, 2.08 before the soak). Nothing else was benchmarked at the same time, and every measurement ran on its own.

## 1. Go benchmarks

```sh
go test -run '^$' -bench 'IdleTick|Admission' -count 6 ./internal/runtime > docs/superpowers/evidence/2026-12-21-plan6/perf-main-runtime.txt
go test -run '^$' -bench 'IslandIndexBuild|RouteSpawnToOak|NavigationSnapshot|ObserveSight|IslandLiquidStep' -count 6 ./internal/world > docs/superpowers/evidence/2026-12-21-plan6/perf-main-world.txt
```

The raw output is in [`perf-main-runtime.txt`](perf-main-runtime.txt) (exit 0, 70.8 s) and [`perf-main-world.txt`](perf-main-world.txt) (**exit 1**, see below). The table gives the median of six runs, with the min–max range as a percentage of the median.

| Benchmark | Median ns/op | Min–max | B/op | allocs/op |
| - | -: | -: | -: | -: |
| IdleTick/kept=0/checkpoint=never | 8,901 | 3.2 % | 52,643 | 59 |
| IdleTick/kept=0/checkpoint=every10 | 540,662 | 4.2 % | 370,344 | 175 |
| IdleTick/kept=10000/checkpoint=never | 9,254 | 3.2 % | 52,643 | 59 |
| IdleTick/kept=10000/checkpoint=every10 | 3,781,658 | 4.4 % | 4,174,229 | 25,505 |
| Admission/new | 77,204 | 0.9 % | 397,492 | 959 |
| Admission/duplicate | 32,974 | 2.0 % | 37,791 | 876 |
| IslandIndexBuild | 49,578,251 | 0.7 % | – | – |
| RouteSpawnToOak | 320,054 | 8.2 % | – | – |
| NavigationSnapshot | 16,183 | 0.5 % | – | – |
| ObserveSight/spawn | 510,088 | 0.7 % | 49,586 | 296 |
| ObserveSight/quarry | 409,230 | 2.3 % | 47,990 | 272 |
| ObserveSight/cliff | 388,354 | 1.4 % | 40,920 | 217 |
| IslandLiquidStep/spill | 70,161 | 0.7 % | – | – |
| IslandLiquidStep/rest (supplementary, `-benchtime 10000x`) | 15,708 | 1.4 % | – | – |

The B/op and allocs/op columns show the first run's values. Benchmarks that do not call `ReportAllocs` have no allocation figures.

### `IslandLiquidStep/rest` fails on `main`

The world command exits 1. `BenchmarkIslandLiquidStep/rest` failed with `water_test.go:519: the island moved at rest` and reports no timing. The file has a single `FAIL` line for it, so it failed on its first count and the other five did not run. The other world benchmarks completed all six counts.

**What I observed.** The benchmark steps the same island state over and over at a fixed `Tick = 5`, and checks only after the loop that nothing was written. The command `go test -run '^$' -bench 'IslandLiquidStep/rest' -benchtime Nx -count 1 ./internal/world` passes for N = 1, 100, 1,000, 3,000, 10,000 and 30,000, and fails for N = 45,000 and 60,000. The default 1 s benchtime at about 16 µs per step needs about 60,000 steps.

**What I did not investigate.** I did not look for the root cause, and I did not read `LiquidSystem.Step`. The failure could be in the benchmark (repeated steps at one tick) or could be real drift in the liquid law at rest.

**It used to pass.** [World 2](../../plans/2026-12-11-world-2-weather.md) recorded the benchmark passing at `-benchtime=1s -count=3` on `f6897c5`. Its rest timings were 15,570 / 15,620 / 15,511 ns and its spill timings 22,560–23,316 ns. So the failure is a regression at default benchtime since then.

To have a baseline for the rest case anyway, I ran this supplementary command (exit 0) and saved its output to [`perf-main-world-liquid-rest.txt`](perf-main-world-liquid-rest.txt):

```sh
go test -run '^$' -bench 'IslandLiquidStep/rest' -benchtime 10000x -count 6 ./internal/world > docs/superpowers/evidence/2026-12-21-plan6/perf-main-world-liquid-rest.txt
```

For a like-for-like comparison, gate 8 should rerun this exact command. If the benchmark is fixed later, it should instead state that the rest case has no default-benchtime baseline from `main`.

## 2. Headless ticks per second

```sh
time go run ./cmd/worldlab vegetation -case island -seed 20261207 -ticks 864000 -out /private/tmp/claude-501/s/544175419618/scratchpad/veg-island-run{1,2,3}
```

The run takes about 24 s, so I ran it three times in a row, each into a new directory. The build cache was warm because `go run ./cmd/worldlab vegetation -h` had run first, so the wall time includes only a cached `go run` link and the world setup. The island case has one arm (`single`). Each report's `durationTicks` is 864,000, and all three `events.sha256` files are identical.

| Run | `time` total (s) | Ticks / wall s | worldlab's own `ticksPerSecond` |
| - | -: | -: | -: |
| 1 | 24.271 | 35,598 | 39,021.04 |
| 2 | 23.823 | 36,267 | 39,355.29 |
| 3 | 24.031 | 35,954 | 38,998.28 |

**Baseline:** 864,000 ticks over a median wall time of 24.031 s gives **35,954 ticks per second**. The range is 35,598 to 36,267, a spread of 1.9 %. Worldlab's own `ticksPerSecond` counts only the simulation loop, without the build and setup, and its median is 39,021.

Raw stdout, the same in every run except for `ticksPerSecond`:

```
island/single firstVisits=2480 lastVisits=2637 visits=729404 eventBytes=6576621 maxParts=14 ticksPerSecond=39021.04
island/single firstVisits=2480 lastVisits=2637 visits=729404 eventBytes=6576621 maxParts=14 ticksPerSecond=39355.29
island/single firstVisits=2480 lastVisits=2637 visits=729404 eventBytes=6576621 maxParts=14 ticksPerSecond=38998.28
```

Each `time` line read like this one from run 1: `24.87s user 0.66s system 105% cpu 24.271 total`. Runs 2 and 3 used 24.75 s and 25.00 s of user time.

## 3. Browser soak (5 minutes)

```sh
pnpm --filter @symbios/web dev        # Vite 8.4.1 ready in 88 ms, http://127.0.0.1:5173/
node apps/web/src/scene/tools/soak.ts http://127.0.0.1:5173/ --minutes 5 > docs/superpowers/evidence/2026-12-21-plan6/perf-main-soak.jsonl
```

The soak exited 0 and wrote nothing to stderr. The raw records are in [`perf-main-soak.jsonl`](perf-main-soak.jsonl). After the run I stopped the dev server and checked that port 5173 was free.

**`coldLoadMs` = 440.** This is the time from just before `page.goto` until creature `ent_000001` had its first current frame, measured under these conditions:

- The Vite dev server had just started, and this was its first page load.
- Vite's dependency cache (`apps/web/node_modules/.vite/deps`) was already on disk. A 1-minute shakedown run on an earlier dev server had written it, from an empty cache. That shakedown measured 466 ms, but it does not count as a baseline.
- Chrome started with a fresh Playwright profile and an empty HTTP cache.
- The stream is the fixture day stream (`stream=day`), so no runtime was involved.

At that first frame the island is not fully drawn yet: the minute 0 sample has 18 draw calls and 16,744 triangles.

**The stream rate depends on `--minutes`.** The tool sets `rate = DAY_SECONDS / (minutes × 60)`, so the 5-minute soak plays the day six times faster than the default 30-minute soak. The URL was `?stream=day&rate=2&view=island&hud=0&quality=high&dpr=1`. To compare, gate 8 must also run with `--minutes 5`.

How to read the fields:

- `frames` and `longFrames` (intervals over 50 ms) are cumulative since the metrics reset at the creature's first frame.
- The interval and CPU percentiles cover the last 1,800 frames, about 15 s at 120 Hz, and the GPU percentiles cover the last 600 timed frames. None of them covers the whole minute.
- The GPU fields come from `EXT_disjoint_timer_query_webgl2`, which Chrome exposed, so all six samples have them.
- `retainedHeapBytes` (heap after a forced GC) is only collected every ten minutes, so the 5-minute run has it only at minute 0: 16,540,824 bytes.
- The renderer was `ANGLE (Apple, ANGLE Metal Renderer: Apple M1 Max, Unspecified Version)`, at 1920 × 1080 with a pixel ratio of 1.
- `contextLost` was false, and `warnings` and `errors` were empty in every sample.

| Minute | Bookmark | Frames (cumulative) | Interval p50 / p95 / p99 ms | CPU p50 / p95 / p99 ms | GPU p50 / p95 ms | Draw calls | Triangles | Geometries | Heap MB | Long frames (cumulative) | Tick |
| -: | - | -: | - | - | - | -: | -: | -: | -: | -: | -: |
| 0 | 1 | 2 | 7.90 / 7.90 / 7.90 | 0.70 / 0.70 / 0.70 | 1.02 / 1.02 | 18 | 16,744 | 19 | 66.0 | 0 | 36,001 |
| 1 | 1 | 7,162 | 8.30 / 9.90 / 10.30 | 1.20 / 4.10 / 4.90 | 4.84 / 6.88 | 240 | 1,102,794 | 242 | 113.9 | 1 | 37,202 |
| 2 | 3 | 14,354 | 8.30 / 9.60 / 10.10 | 1.40 / 4.20 / 5.10 | 1.48 / 3.42 | 77 | 88,182 | 413 | 106.9 | 1 | 38,401 |
| 3 | 4 | 21,554 | 8.30 / 9.70 / 10.20 | 0.90 / 3.90 / 5.50 | 2.51 / 4.75 | 85 | 200,778 | 413 | 110.0 | 1 | 39,601 |
| 4 | 6 | 28,754 | 8.30 / 9.90 / 10.30 | 0.70 / 3.40 / 4.70 | 4.44 / 8.15 | 85 | 974,950 | 424 | 107.0 | 1 | 40,801 |
| 5 | 9 | 35,950 | 8.30 / 10.00 / 10.20 | 1.10 / 4.10 / 4.90 | 5.10 / 8.41 | 243 | 1,102,894 | 425 | 110.8 | 1 | 41,991 |

The bookmarks are 1 island, 3 creature, 4 cabin, 6 spine and 9 map. Each row's bookmark was the view held during the minute before its sample. The interval p50 was 8.3 ms (about 120 fps, apparently the display's refresh rate) in every view.

## The `soak.ts` change

`apps/web/src/scene/tools/soak.ts` now takes `--minutes N` (default 30, a positive whole number). Its first record starts with `coldLoadMs`. Everything else is unchanged. `pnpm --filter @symbios/web typecheck` exited 0.
