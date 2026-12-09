# Plan 3 proof: the viewer on blocks, 9 December 2026

This folder holds the evidence for Plan 3, Task 8. It compares the block viewer (after) with the heightfield viewer it replaces (before): review captures, frame and GPU times, cold load, a local block edit, the live mirror check and a 30-minute soak. The compact numbers, with every run, are in [`measurements.json`](measurements.json).

**The Plan 3 look gate stays open until Jérôme approves these captures.** Plan 4, merge and deployment are separate decisions.

## Verdicts

| Gate | Before | After | Verdict |
| - | - | - | - |
| Whole-island GPU time, median of `gpuP50` over 5 interleaved `day-island` runs | 3.34 ms | 3.00 ms | **Pass, but fragile** (see below) |
| Cold load to the first usable frame, median of 5 interleaved runs, `?stream=day` | 861 ms | 893 ms | **Fail**: 32 ms (3.7 %) slower; every after run is slower than every before run |

**Decision (Jérôme, 9 December 2026):** the cold-load miss is accepted as a detail and plan 3 moves on. The cause is known: until the first frame, terrain meshing runs one slice per display frame and the scatter templates load one at a time, so a 60 Hz display costs about 320 ms more (see below). A task-paced loader is the fix when load time matters again.

Both verdicts are **for this machine, an Apple M1 Max**. The brief asks for the M2 host, and that host was not measured. A gate on the M2 needs these runs repeated there.

- **GPU pass is fragile.** The after runs fall into two modes: 2.93, 3.00 and 2.99 ms, and 4.17 and 4.16 ms. The two slow runs are above every before run. Their draw calls, triangles, geometries and heap are the same as the fast runs', and their load averages (5.22 and 5.88) are no higher than the fast runs' (6.52, 4.81, 7.10). The slow mode is unexplained.
- **Close views cost more GPU time.** Each of the five close and medium shots is slower after, at a median of 3.5–3.9 ms against 1.7–2.4 ms before. No gate covers these shots. Shadow-map refreshes (40 in 480 frames on both) and scene lights (one sun, one hemisphere, one ambient and three point lights on both) are the same. Hiding the water saved about 0.2 ms. The cause is not found.

## Setup

| | |
| - | - |
| Machine | Apple MacBook Pro, Apple M1 Max, 10 cores. Chrome's renderer string is "ANGLE (Apple, ANGLE Metal Renderer: Apple M1 Max)". **This is not the M2 host the brief names.** |
| Browser | Chrome 158.0.8127.109, headed, through playwright-core |
| Viewport | 1600 × 900 at DPR 2 (a 3200 × 1800 drawing buffer), quality `high` |
| Display | The window was pinned to the built-in 120 Hz display with `--window-position 740,1460`. Unpinned, the first sanity pair landed on different displays: before at 60 Hz, after at 120 Hz. Every compared pair below ran at an 8.3 ms frame interval. |
| Before | `3d9f68d`, the last commit before Plan 3: the heightfield viewer, replay only. It ran from a temporary worktree (`git worktree add … 3d9f68d`, `pnpm install --frozen-lockfile`), since removed. Its own `capture.ts` was used, with one uncommitted line added to pass `--window-position` to Chrome. Its cold load was timed with the after revision's `cold-load.ts` pointed at its server. |
| After | The block viewer code of `321e1ca`. The later commits `44d195d`…`0895f01` change only tools and docs. The GPU and cold-load runs used the tools of `40bea4c`. The edit timing, stream checks and live check used `0895f01`. |
| Servers | `pnpm --filter @symbios/web dev --port 5310` (after) and `--port 5311` (before), as the brief sets up. Port 5173 was left alone. |
| Background load | A foreign process held about 100 % of one core when measuring began, and it was not stopped. It had exited on its own by 17:33 local time, after the soak; when it exited was not recorded. The one-minute load average was 4.7–8.3 during the GPU and cold-load runs, and each run's figure is in `measurements.json`. Before and after runs were interleaved (before, after, before, …) under one browser so that the load fell on both alike. |

## GPU and frame times

```sh
# five times, alternating revisions, each into a fresh directory
pnpm --dir apps/web run capture -- --base <server> --out <fresh dir> \
  --shots day-island,day-home,day-cabin,day-creature-closeup,day-falls,dusk-pond --no-checks --window-position 740,1460
```

Each shot waits for ready and its settle time, then reads the scene's metrics ring: the last 600 GPU timer samples, about 5 s at 120 Hz. The GPU timer (`EXT_disjoint_timer_query_webgl2`) reported on every shot of every run. The table gives medians over 5 runs, before / after.

| Shot | GPU p50 ms | GPU p95 ms | Interval p50 ms | Interval p95 ms | CPU p50 ms | CPU p95 ms | Draw calls | Triangles | Geometries | JS heap MB |
| - | - | - | - | - | - | - | - | - | - | - |
| day-island | 3.33 / **3.00** | 5.54 / 5.33 | 8.3 / 8.3 | 9.1 / 9.2 | 0.9 / 0.8 | 1.3 / 1.1 | 164 / 202 | 1686k / 1588k | 227 / 265 | 108 / 103 |
| day-home | 2.39 / 3.90 | 4.89 / 5.48 | 8.3 / 8.3 | 9.2 / 9.1 | 0.7 / 0.7 | 1.3 / 1.6 | 93 / 97 | 798k / 775k | 130 / 134 | 70 / 186 |
| day-cabin | 1.81 / 3.62 | 4.79 / 5.51 | 8.3 / 8.3 | 9.1 / 9.2 | 0.7 / 0.6 | 1.4 / 1.6 | 65 / 65 | 172k / 166k | 76 / 76 | 125 / 106 |
| day-creature-closeup | 1.74 / 3.79 | 4.83 / 5.54 | 8.3 / 8.3 | 9.2 / 9.1 | 0.8 / 0.8 | 1.4 / 1.5 | 98 / 61 | 131k / 83k | 71 / 77 | 66 / 83 |
| day-falls | 2.14 / 3.45 | 4.71 / 5.32 | 8.3 / 8.3 | 9.0 / 9.2 | 0.5 / 0.5 | 1.1 / 1.2 | 54 / 69 | 456k / 431k | 74 / 90 | 55 / 82 |
| dusk-pond | 2.35 / 3.63 | 4.57 / 5.53 | 8.3 / 8.3 | 9.3 / 9.1 | 0.6 / 0.6 | 0.9 / 0.9 | 48 / 47 | 85k / 78k | 69 / 68 | 71 / 92 |

Every run's `gpuP50`, in run order (ms). The one-minute load average at the start of each run (before / after) was 8.34 / 6.52, 5.28 / 5.22, 5.28 / 4.81, 4.75 / 5.88 and 5.03 / 7.10.

| Shot | Before | After |
| - | - | - |
| day-island | 3.23, 3.38, 3.33, 3.33, 3.35 | 2.93, 4.17, 3.00, 4.16, 2.99 |
| day-home | 2.10, 2.50, 2.42, 2.39, 2.38 | 3.75, 3.90, 3.89, 3.94, 2.26 |
| day-cabin | 1.71, 1.83, 1.81, 1.80, 1.85 | 3.62, 3.79, 3.57, 3.82, 2.12 |
| day-creature-closeup | 1.66, 1.85, 1.74, 1.60, 1.93 | 3.67, 3.86, 3.97, 3.79, 3.42 |
| day-falls | 1.91, 2.16, 2.13, 2.14, 3.24 | 3.61, 3.45, 3.05, 3.57, 3.19 |
| dusk-pond | 2.21, 2.45, 2.34, 2.35, 2.85 | 3.63, 3.44, 3.96, 3.73, 2.73 |

- **Frame interval.** Both revisions hold 120 Hz in every shot. Even the slower close views use under half of the 8.3 ms frame.
- **Spread.** Run 5 broke the pattern on both sides: the after revision was fast on home and cabin, and the before revision was slow on falls and pond.
- **Counts.** Draw calls and triangles come from the sampled frame. They include the shadow pass when that frame refreshed it (the before revision's home run 1 shows 187 calls and 1,198k triangles), so the medians are used.
- **Scale.** The whole-island view is about 3 ms on both. The block world spec quotes "about 10 ms p50 at DPR 2" for today's viewer. On this machine the before revision measured 3.3 ms, so that figure is not a like-for-like reference.

## Cold load

```sh
pnpm --filter @symbios/web run cold-load --compare before=http://127.0.0.1:5311,after=http://127.0.0.1:5310 \
  --pages day --runs 5 --window-position 740,1460
```

Each run opens a fresh browser context with the HTTP cache disabled (DevTools protocol), after one unmeasured load per server to warm the dev server's module transforms. It is timed from navigation to the end of the first animation frame in which `window.symbios.ready` is true. That is the only signal both revisions have. Before, it is set once the heightfield, props and scatter are built (all synchronously in `init`). After, it is set once the verified baseline's terrain, props and scatter are drawn. Then the context turns the cache on, reloads once to fill it and reloads again for the warm time.

**The gate uses the replay page.** The before revision has no live mode, so `?stream=day` is the only page that both revisions serve.

| | Before (heightfield) | After (blocks) |
| - | - | - |
| Cold ready, every run (ms) | 874, 853, 864, 861, 860 | 900, 897, 893, 880, 884 |
| **Cold ready, median** | **861 ms** | **893 ms** |
| Warm reload, median (every run) | 863 ms (877, 867, 862, 863, 861) | 888 ms (904, 882, 888, 876, 891) |
| Longest main-thread task, median | 512 ms (4 tasks over 50 ms per run) | none over 50 ms |
| JS heap, peak while loading / retained after GC, median | 71 / 13 MiB | 128 / 16.8 MiB |
| Network transfer (dev server, unbundled modules) | 20,056 KiB | 20,085 KiB |
| Load average per run | 4.98, 5.02, 5.46, 4.78, 4.93 | 5.11, 5.07, 4.94, 4.67, 4.73 |

The after revision never blocks the main thread for long, while the before revision blocks it for half a second. It still reaches ready later.

### Load phases, after revision (median of 5, ms from navigation)

The `symbios:*` spans of `scene/timing.ts`. The live page is the candidate's own: through the dev proxy to a local runtime (`cold-load --base http://127.0.0.1:5310 --pages live --runs 5`). The before revision has no spans.

| Phase | Day replay: starts at / takes | Live: starts at / takes |
| - | - | - |
| Blocks fetch (transfer) | 175 / 4.6 | 232 / 68.6 |
| JSON parse | 180 / 0.9 | (in the fetch) |
| Schema check (Ajv) | 181 / 8.5 | 301 / 3.6 |
| Block store: validate, fingerprint and build, in one pass per chunk | 218 / 245 wall, 189 CPU in 22 slices of at most 24 ms | 304 / 208 wall, 190 CPU in 22 slices of at most 24 ms |
| Baseline publish (hydration): ground, water, contacts, shadow ground, fireflies | 463 / 27.5 | 511 / 28.6 |
| Terrain mesh: first slice, last slice end | about 490, about 800 | about 540, about 860 |
| Terrain mesh, total | 226 in 19 slices of at most 12.8 ms | 229 in 19 slices of at most 12.9 ms |
| Props | 486 / 90.5 | 537 / 94.6 |
| Scatter | 578 / 246 | 632 / 251 |
| Shader precompile | 823 / 30.4 | 885 / 27.9 |
| **First usable frame (ready)** | **893** (median) | **948** (median; warm 953) |
| JS heap peak / retained | 128 / 16.8 MiB | 128.5 / 15.5 MiB |

Validation and fingerprinting share one pass since Task 8a: each chunk is decoded once and hashed from that decode, so the two have no separate spans. Together they take 189 ms of CPU. For context only, the roadmap's historical figures were about 42 ms for validation and 4.8 ms for the world hash.

### Why the cold load is slower, and the fix that did not work

Mesh generation was measured on its own, as the brief asks. It is not what bounds the load. Terrain meshing ends at about 800 ms. Scatter ends at about 830 ms and the shader precompile at about 860 ms, so the critical path runs through props and scatter.

Measured alone after load, `buildScatter` takes 14 ms with its templates loaded and 28 ms with a fresh asset library. During the load it takes 246 ms. It requests its 13 rule templates one at a time, and each load waits for a frame that also carries a 12.8 ms terrain slice.

- **Spike (uncommitted, reverted):** all scatter templates requested together, 3 interleaved pairs.
  - Scatter fell to 64 ms, and the precompile finished at about 700 ms.
  - Ready got later: 964 ms after against 909 ms before, at load averages of 5–8.
  - Props and scatter now drew during the terrain build, which stretched the terrain's 19 slices from about 310 ms to about 455 ms (done at about 960 ms). The terrain became the bound.
- **What remains is main-thread work.** After module load, about 190 ms of verification, 226 ms of meshing, about 140 ms of props, scatter and precompile, and the frames in between are more work than the heightfield's single 512 ms task. Moving verification or meshing off the main thread (the brief's worker remedy) is the lever left. That is not a small change, so it was not made here.

### Supplementary: a 60 Hz display

This was labelled supplementary before it was run. The same comparison ran with the window on a 60 Hz external display (`--window-position 200,200`). The tool did not verify the refresh rate.

| | Before | After |
| - | - | - |
| Cold ready (ms) | 1537, 1054, 991, 1018, 1112 (median 1054) | 1242, 1374, 1341, 1494, 1389 (median 1374) |
| Warm reload, median | 1022 ms | 991 ms |
| Longest task, median | 654 ms | 61 ms |

The after revision meshes one terrain slice per frame, so a 60 Hz display stretches its load: it was 320 ms slower than before here, against 32 ms at 120 Hz. The load average was 6.5–7.6 during these runs.

## A block edit at a region corner

`capture.ts --edit` (also part of the full checks). On the day replay at the `home` bookmark, it places one stone block on the ground at four corners of the 32 m render regions near the island's centre, one after another. These blocks are (255, 18, 255), (191, 22, 255), (255, 28, 191) and (319, 23, 255).

Each edit is applied through `BlockStore.applyChange`, the seam Plan 4's `blocks_changed` binds. Its chunk stamp is computed with the shared codec. It reaches the scene as an edit publication through a stand-in sync, because no block change crosses the stream in Plan 3. This is a local scripted edit, not Plan 4's live two-frame gate.

| | Result (4 edits, 2 runs) |
| - | - |
| Dirty chunks per edit | 4 (the cell's chunk and those its one-cell halo reaches) |
| Region meshes replaced per edit | 4 regions, fine and coarse, all four around the corner (for example `blocks_3_3`, `blocks_3_4`, `blocks_4_3`, `blocks_4_4`) |
| Frame in which the changed mesh is drawn | **the first frame after the publication**, every edit |
| Publication to drawn | 13.7–17.4 ms |
| Publish (ground, water, contacts, shadow ground, fireflies) | 1.2–4.9 ms; the first edit is the slowest |
| Terrain mesh for the edit | 0.7–1.2 ms, within the 4 ms edit budget |

## Live mirror check

```sh
pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts --window-position 740,1460
```

**Result: pass**, with 0 failures and 0 console errors.

The check:

- builds `./cmd/runtime` and starts it on a free loopback port (64894) with the walk-to-oak command file and no operator configuration;
- starts a Vite dev server (64895) whose `/v1` proxy (WebSocket included) points at it;
- opens the live page in two independent browser contexts.

| | Viewer A | Viewer B | Runtime snapshot |
| - | - | - | - |
| First epoch | `ep_25fwnd17qrzn49cntwr4`, live, ready | same | `ep_25fwnd17qrzn49cntwr4` |
| Block fingerprint recomputed in the page from all 5,120 chunks' cells, wet bits and bodies (about 280 ms) | `3e5df26d335c01ad` | `3e5df26d335c01ad` | `3e5df26d335c01ad`, revision 0 |
| Runtime stopped (SIGTERM) | disconnected | disconnected | |
| New process, same port, 209 ms later | | | `ep_hcyy07ygyhcsyrtpq5j3` |
| Converged on the new epoch (live, ready, sync and drawn store in the new epoch) | 873 ms after the restart | 887 ms | |
| Block downloads | 1 → 2 | 1 → 2 | |
| Recomputed fingerprint, new epoch | `3e5df26d335c01ad` | `3e5df26d335c01ad` | `3e5df26d335c01ad` |

The restart was quick enough that no reconnect was refused, so the "refused while down" allowance went unused. The check stopped its browser, dev server and runtime, and the ports were free afterwards. Live edit and save/restore scenarios keep their later roadmap gates.

## Replay and live capture checks

`pnpm --filter @symbios/web capture --base http://127.0.0.1:5310 --live --window-position 740,1460 --out <scratch>`: all 19 shots, the stream checks, the edit timing and the live page through a runtime on port 18380. **Exit 0.** There were 0 page errors, 2,991 requests and 0 request violations: no heightfield read, no runtime call from a replay, no recorded export read when live.

| Check | Phases | Largest step / cap | Snaps | Step violations |
| - | - | - | - | - |
| revision-gap | live → resyncing → live → stale | 0.0387 m in 17.6 ms (1.00) | 0 | 0 |
| epoch-change | live → resyncing → live → stale | 0.0550 m in 25.0 ms (1.00) | 0 | 0 |
| island-walk | live ⇄ stale (the fixture's gaps) | 0.0846 m in 42.3 ms (1.00) | 0 | 0 |
| day stream, socket dropped and resumed | disconnected → connecting → live, 1 backfill | 0.0112 m in 9.5 ms (0.52) | 0 | 0 |
| tracker self-test (0.5 m nudge) | | reported | | 1 (expected) |
| live page | live, ready in 802 ms, sync live at event 4 | | | |
| live socket stalled | stale 5,008 ms after the last message (limit 5,050), banner 134 ms later (limit 300), live again after | | | |

## Soak

`pnpm --dir apps/web exec node src/scene/tools/soak.ts http://127.0.0.1:5310/`, on the after revision only.

The run was 1920 × 1080 at DPR 1, quality high, on the day replay. The camera stepped through the bookmarks `1, 3, 4, 6, 9` (island, creature, cabin, spine, map), one per minute.

**The soak was cut to 20 minutes, as requested during the run.** The tool runs 30 minutes. It was stopped after the minute-20 sample, which includes the 10-minute retained-heap check. The replay rate is set for a 30-minute day, so the run covered two thirds of it (ticks 36,000 → 39,994). The process was stopped by signal, so the tool's own exit status does not apply. Every sample passed the tool's stability check.

| | Result over 20 minutes (21 samples) |
| - | - |
| Frames | 143,905: 120.5 fps every minute after the first |
| Frame interval | p50 8.3 ms every minute. p95 9.0–9.3 ms, p99 9.3–9.4 ms |
| CPU per frame | p50 0.4–0.8 ms, p95 0.7–2.8 ms |
| Page errors, console errors, failed requests, lost WebGL context, asset or entity warnings | 0 |
| Replay | phase live throughout. The tick advanced every minute (200 per minute, except 194 in minute 16) |
| Retained JS heap after GC, minutes 0 / 10 / 20 | 10.4 / 18.7 / 19.2 MiB |
| JS heap at sample, minutes 1 → 20 | 84.3 → 88.7 MB, ranging 81.5–89.1 |
| Geometries | 181 at minute 1 → 336 by minute 7, then 336–339 until minute 20. Textures stay at 3 |

- **Heap.** Minute 0 is taken before any bookmark change, so the step from 10.4 to 18.7 MiB includes the first visit to each view. The second 10 minutes added 0.5 MiB.
- **Geometry growth.** It stops once every bookmark has been seen.
- **GPU time per bookmark.** It rises during the run. The island view went 3.25, 2.40, 3.63 and 4.27 ms at minutes 1, 6, 11 and 16. The map view went 1.96, 2.46, 4.05 and 3.23 ms.
  - The time of day moves with the run, so 20 minutes cannot separate a GPU trend from the day's lighting.
  - The frame interval never moved.

## Before and after

Repetition 3 of 5 of each revision; every repetition was measured and is in `measurements.json`. Click a thumbnail for the 3200 × 1800 original.

| Bookmark | Before (heightfield, `3d9f68d`) | After (blocks) |
| - | - | - |
| `island`, `seek=118` | [![day-island before](before/thumbs/day-island.jpg)](before/day-island.jpg) | [![day-island after](after/thumbs/day-island.jpg)](after/day-island.jpg) |
| `home`, `seek=118` | [![day-home before](before/thumbs/day-home.jpg)](before/day-home.jpg) | [![day-home after](after/thumbs/day-home.jpg)](after/day-home.jpg) |
| `cabin`, `seek=200` | [![day-cabin before](before/thumbs/day-cabin.jpg)](before/day-cabin.jpg) | [![day-cabin after](after/thumbs/day-cabin.jpg)](after/day-cabin.jpg) |
| `creature`, `seek=86` (the eat perform) | [![day-creature-closeup before](before/thumbs/day-creature-closeup.jpg)](before/day-creature-closeup.jpg) | [![day-creature-closeup after](after/thumbs/day-creature-closeup.jpg)](after/day-creature-closeup.jpg) |
| `falls`, `seek=118` (water detail; the footbridge is at the top) | [![day-falls before](before/thumbs/day-falls.jpg)](before/day-falls.jpg) | [![day-falls after](after/thumbs/day-falls.jpg)](after/day-falls.jpg) |
| `pond`, `seek=395` (dusk water detail) | [![dusk-pond before](before/thumbs/dusk-pond.jpg)](before/dusk-pond.jpg) | [![dusk-pond after](after/thumbs/dusk-pond.jpg)](after/dusk-pond.jpg) |

What the review asked to check, as these captures show it (for Jérôme to judge):

- **Block silhouettes against the ground.**
  - Terraces, cliffs and the falls read as whole blocks with flat tops and level courses.
  - From the island bookmark, the volume's square edge shows: the sea floor shows through the translucent sea inside the 256 m volume, and the horizon water beyond it has no floor under it.
- **Original fine-voxel props.** Trees, stones, flowers, the cottage, the fence and the creature are unchanged and read as before. The cottage and its surroundings are almost identical in `cabin`.
- **The creature's feet.** In `creature` the sprout stands on the block ground with both feet on the top face and its shadow attached. The fixture checks put every recorded pose on block support (1,617 positions, 0 off support).
- **Water under the bridge.** In `falls` the footbridge at the top spans the outflow, and water runs under it at its own level. The before revision drew a wooden bridge prop with rails, while the after revision shows a flat deck.
- **The water itself.**
  - It is a uniform saturated blue (`rgba(28, 191, 255)` at 75 % opacity), where the before revision used a paler teal with a shoreline and surface detail.
  - The falls are translucent blue sheets that show the cliff behind them, where they were white streaked curtains with foam.

## Look questions for Jérôme

1. **Stone strata.** Stone changes between two tones in 3-layer bands (`falls`, `home` terraces). The heightfield had finer courses. Keep?
2. **Closed volume edges.** The volume's sides are drawn closed, so the island view shows a square slab of sea with the sea floor visible inside it and floorless horizon water beyond (`island`). Keep, or hide the edge?
3. **One-tone paths.** Paths are one tone, without the darker outer edge they had (`home`, `cabin`, `creature`). Keep?
4. **Tilled soil.** Tilled soil is block rows, not plank beds (`cabin`, `pond`). It also has a far tone beyond its two near tones. Keep?
5. **Building walls.** Walls stripe every 3 layers. Keep?
6. **Deep sea floor.** The deep sea floor is no longer drawn in one far tone (`island`). Keep?
7. **Water surface ripple.** The ripple is retired: the water is flat, with no waves and no contact ripple. Should a contact effect come back (the roadmap's "contact wetness")?
8. **Water and falls.** The water is a saturated blue instead of teal, and the falls are translucent sheets instead of white curtains (`falls`, `home`, `pond`). Is that the intended look?
9. **Footbridge.** The bridge prop with rails is gone, and a flat deck crosses the outflow (`falls`). Intended?

## Commands run

| Command | Result |
| - | - |
| The interleaved review captures (above), 5 per revision | all 10 exit 0, 0 page errors |
| `cold-load --compare … --pages day --runs 5 --window-position 740,1460` | before 861 ms, after 893 ms: **gate fails** |
| The same with the scatter spike, `--runs 3` | before 909 ms, after 964 ms (spike reverted) |
| The same on the 60 Hz display (supplementary) | before 1,054 ms, after 1,374 ms |
| `cold-load --base http://127.0.0.1:5310 --pages live --runs 5` (runtime on 18380) | ready 948 ms, warm 953 ms, no task over 50 ms |
| `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts --window-position 740,1460` | pass, exit 0 |
| `pnpm --filter @symbios/web capture --base http://127.0.0.1:5310 --live --window-position 740,1460 --out <scratch>` | exit 0 |
| `pnpm --dir apps/web exec node src/scene/tools/soak.ts http://127.0.0.1:5310/` | stopped after 20 of 30 minutes, as requested. 0 errors, 120 Hz throughout, retained heap 10.4 / 18.7 / 19.2 MiB |
| `make ci` | exit 0. Contracts 338, mind 23 and web 333 tests passed. Go `go test ./...` ok (results cached: no Go change since the last run). Smoke passed (runtime and mind, no OpenAI). **The `internal/store` Postgres tests were skipped**: `SYMBIOS_TEST_DATABASE_URL` was unset. |
| `pnpm --filter @symbios/web build` | exit 0 |
| `pnpm --filter @symbios/web run assets:check` | 58 runtime files match their sources |
| `pnpm --filter @symbios/web run fixtures:check` | 2,393 messages, 0 invalid; 301 block summaries, 0 not naming the export `3e5df26d335c01ad`; 1,617 positions, 0 off their block support |

## Not measured or skipped

- **The M2 host.** Every number here is from the M1 Max, so neither gate is established on the M2.
- **A production build comparison** (`vite preview` of both revisions). Only the dev servers were compared.
- **Fetch/transfer split for the heightfield's own load phases.** The before revision has no phase spans, so only its ready time, tasks and heap are comparable.
- **Cause of the close-view GPU cost and of the after revision's slow GPU mode.** Both were probed but not found.
- **Night shots and the rest of the 19 bookmarks as before/after pairs.** The after revision's full 19-shot capture ran (exit 0) but is not committed, and the before revision captured only the six review shots.
- **The last 10 minutes of the 30-minute soak**, cut as requested during the run.
- **Live edits and save/restore across the runtime.** These keep their later roadmap gates (Plan 4 and Wave 2).
