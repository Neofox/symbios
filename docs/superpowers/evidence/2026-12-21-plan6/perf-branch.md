# Plan 6 gate 8: the branch against `main`

Measured on 23 December 2026, 00:10–00:27 KST. Both sides ran on the same
machine, in alternating order, one process at a time. The numbers in
[perf-main.md](perf-main.md) belong to another computer and are not compared
here.

## Source, machine and method

- **`main`:** `571a476`. **Branch:** `9358007`. Each in its own clean
  checkout, built with Go 1.27.4.
- **Machine:** Apple M2 Pro (10 cores), 16 GiB, macOS on Darwin 27.0.0, on
  mains power. Node 26.14.0, pnpm 12.27.0.
- **Load:** the desktop was in light use. The 1-minute load average fell from
  10.0 to 5.1 over the first five of the twelve benchmark runs, and stayed
  between 2.4 and 4.0 after that. [Every run's load](perf-m2pro/load.txt).
  Alternating the sides puts the busier start on both.
- **Go benchmarks:** six rounds, `main` first in the odd ones. Each round ran
  the commands of [gate 8](gate.md#gate-8-performance-on-this-machine) with
  `-count 1` from prebuilt test binaries. `IslandLiquidStep/rest` ran at
  `-benchtime 10000x` on both sides, because `main` fails at the default
  length.
- **Browser:** the Ardia browser, not `soak.ts`, which starts its own Chrome.
  Same page as the soak (`?stream=day&rate=2&view=island&hud=0&quality=high&dpr=1`),
  1920 × 1080 at pixel ratio 1, from each side's Vite dev server.
  [One page load](perf-m2pro/frames.js) holds five views for 10 s each and
  samples the last 7.5 s with `window.symbios.scene.metrics`. Three loads a
  side, alternating. Vite's cache was warm on the branch from one probe load
  and cold on `main`'s first.

Medians below. A positive change means the branch is slower, except in the
ticks-per-second row.

## Go benchmarks

| Benchmark | `main` ns | Branch ns | Change | Per round, % |
| - | -: | -: | -: | - |
| IslandIndexBuild | 47,072,270 | 47,116,187 | +0.1% | +3 −2 0 0 0 −1 |
| RouteSpawnToOak | 304,437 | 316,103 | +3.8% | −1 +4 +2 +4 +5 +2 |
| NavigationSnapshot | 15,371 | 8,503 | **−44.7%** | −47 −49 −45 −44 −45 −44 |
| ObserveSight/spawn | 493,812 | 521,210 | +5.5% | +3 +6 +8 +16 −1 +5 |
| ObserveSight/quarry | 372,748 | 372,380 | −0.1% | +1 +3 −3 0 0 0 |
| ObserveSight/cliff | 365,154 | 374,438 | +2.5% | +4 +7 0 −1 +5 +3 |
| IslandLiquidStep/spill | 65,301 | 68,616 | +5.1% | +4 −3 +7 +5 +7 +5 |
| IslandLiquidStep/rest (`10000x`) | 14,826 | 14,984 | +1.1% | +1 +2 +1 0 +1 +3 |
| IdleTick/kept=0/checkpoint=never | 8,126 | 9,166 | **+12.8%** | +10 +11 +12 +10 +17 +12 |
| IdleTick/kept=0/checkpoint=every10 | 459,190 | 465,540 | +1.4% | −2 +4 0 +4 +3 −1 |
| IdleTick/kept=10000/checkpoint=never | 8,370 | 9,403 | **+12.3%** | +12 +11 +12 +12 +18 +13 |
| IdleTick/kept=10000/checkpoint=every10 | 3,659,548 | 3,607,502 | −1.4% | −2 −6 −1 0 −1 0 |
| Admission/new | 73,620 | 74,752 | +1.5% | +2 +1 +2 +1 +2 +2 |
| Admission/duplicate | 32,397 | 32,860 | +1.4% | +3 −1 +2 0 +3 +2 |

- **IdleTick is really slower,** in every round. The cottage opens with seven
  placed objects where the cabin was one entity, so the world has 12 opening
  entities instead of 6. A tick makes 85 allocations instead of 59. The cost
  is about 1 µs of a 100 ms tick.
- **NavigationSnapshot is really faster.** Each snapshot walks every cell of
  every solid object. The cabin was one large solid object; the cottage's
  walls are blocks, which the prebuilt index already holds.

Raw output: [`main` world](perf-m2pro/main-world.txt),
[`main` runtime](perf-m2pro/main-runtime.txt),
[branch world](perf-m2pro/branch-world.txt),
[branch runtime](perf-m2pro/branch-runtime.txt). No benchmark failed.

## Headless ticks per second

`worldlab vegetation -case island -seed 20261207 -ticks 864000`, three runs a
side, from prebuilt binaries.

| Side | Wall time, s | Median, s | Ticks per second |
| - | - | -: | -: |
| `main` | 23.46, 21.95, 21.60 | 21.95 | 39,362 |
| Branch | 23.71, 22.63, 21.87 | 22.63 | 38,179 (−3.0%) |

Raw output: [`main`](perf-m2pro/main-headless.txt),
[branch](perf-m2pro/branch-headless.txt).

## Browser

Raw records: [frames.jsonl](perf-m2pro/frames.jsonl). Every view on both
sides held a median frame interval of 8.3 ms, 120 frames a second. No context
was lost, and there were no warnings.

| Measure | `main` | Branch | Change |
| - | -: | -: | -: |
| Cold load | 340 ms | 307 ms | −9.7% |
| GPU p50, island | 4.57 ms | 4.54 ms | −0.7% |
| GPU p50, creature | 2.78 ms | 2.55 ms | −8.3% |
| GPU p50, cabin / cottage | 2.62 ms | 2.62 ms | +0.1% |
| GPU p50, spine | 3.78 ms | 3.74 ms | −1.2% |
| GPU p50, map | 4.14 ms | 4.09 ms | −1.2% |
| CPU p50, island | 0.7 ms | 0.7 ms | 0% |
| CPU p50, creature | 1.6 ms | 1.8 ms | +12.5% |
| CPU p50, cabin / cottage | 1.4 ms | 1.9 ms | **+35.7%** |
| CPU p50, spine | 1.5 ms | 1.6 ms | +6.7% |
| CPU p50, map | 1.1 ms | 1.1 ms | 0% |

### The cottage's CPU time

The +35.7% crosses the 20% line, so it was measured again on the quiet
machine, twice a side, in the same order of views. This time
[a script](perf-m2pro/dist.js) kept the cost of every frame instead of
percentiles.

| Side | Frames | Mean ms | p25 | p50 | p75 | p95 | Shadow redraws |
| - | -: | -: | -: | -: | -: | -: | -: |
| `main` | 895 | 1.88 | 1.2 | 1.8 | 2.1 | 3.5 | 195 |
| Branch | 901 | 1.79 | 0.8 | 1.6 | 2.4 | 3.9 | 273 |
| Branch | 901 | 1.81 | 0.7 | 1.7 | 2.6 | 3.9 | 275 |
| `main` | 896 | 1.82 | 0.8 | 1.5 | 2.6 | 3.7 | 194 |

**The branch is not slower there: a frame costs 1.80 ms on average, against
1.85 ms on `main` (−3%).** The first reading was a property of the median.
Frames come in two kinds: plain ones, at about 1.4 ms on average, and ones
that redraw the sun's shadow map, at about 3 ms. The median falls between the
two and moves with small changes in their mix: `main` alone gave 1.4 to
1.8 ms over five loads. The view also differs, since `main` shows the cabin.

Two real changes are inside that average:

- Keeping the entities up to date costs 0.15 ms a frame instead of 0.08.
- The branch redraws the shadow map more often, 36 times a second instead of
  26, and each redraw costs less. Why it redraws more was not investigated.

## Verdict

Nothing runs more than 20% slower than on `main`. The largest real slowdown
is the idle tick, at 12–13%.
