# Scene: the voxel island renderer (Wave 0B)

This folder holds the observer's 3D world: a handcrafted voxel island, the creature and its home. It is drawn from the shared stream contracts and simulates nothing. Time of day, poses, growth, resources and inventories all come from `StreamMessage`s that pass through `StreamTracker` (ADR 0005). The renderer interpolates and decorates but never decides.

```
StreamTransport ──► StreamDriver ──► WorldStore ──────────► EntityRegistry ──► three.js scene
(1D WebSocket,       (StreamTracker:    (entities, env,         (variants, cutaway,
 ReplayTransport)     apply / resync /    recent events)          lights, held items)
                      backfill / stale)
                         └──────────► PoseInterpolator ──► CreatureController (clips, gaze, blink, droop)
```

## Run it

```sh
pnpm install --frozen-lockfile
pnpm --filter @symbios/web assets      # compile assets/source → assets/runtime (deterministic)
pnpm --filter @symbios/web dev         # http://127.0.0.1:5173/
```

| URL parameter | Values | Effect |
| - | - | - |
| `stream` | `day` (default), `island-walk`, `revision-gap`, `epoch-change` | Synthetic day, or a contract fixture from `@symbios/contracts/fixtures` |
| `seek` | seconds | Start the day stream mid-day (server snapshot at that time) |
| `view` | `island`, `creature`, `cabin`, `pond`, `garden`, `map` | Camera bookmark |
| `rate` | number | Replay speed |
| `quality` | `high`, `balanced`, `low` | DPR cap and shadow map size |
| `dpr` | number | Fixed pixel ratio (benchmarks) |
| `hud=0`, `follow=1`, `cinematic=1` | | Hide the HUD, follow the creature, slow drift |

Keys: `1`–`6` bookmarks, `Q`/`E` rotate 45°, `F` follow, `P` perspective/ortho, `C` cutaway, `Tab` cinematic, `H` HUD, `G` fullscreen, `WASD` pan. The mouse is look-only: left-drag pans, right-drag or Alt-drag orbits, the wheel zooms, and a click inspects an entity.

The HUD's "drop connection" button simulates a socket drop. Pressing it again reconnects, skipping the messages the server sent during the outage.

## Layout

| Path | Role |
| - | - |
| `stream/driver.ts` | Wraps `StreamTracker`. Applies actions, requests resync and backfill, tracks connection phase (live, resyncing, stale, disconnected) |
| `stream/world-store.ts` | Projection of snapshots and deltas (upserts, then poses, then removals), plus a ring of recent events |
| `stream/interpolation.ts` | Sim-time playback 150 ms behind the newest sample. No extrapolation. Speed-capped catch-up (max(2.2 m/s, 2× server speed), snap beyond 10 m). Holds while frozen |
| `stream/replay.ts` | Stand-in for the 1D socket: schedules recorded messages on sim time, answers resync and backfill, simulates drops and reconnects |
| `fixtures/day-stream.ts` | Synthetic compressed day (600 s) on the shared terrain: sleep, wake, water, gather, eat, drink, inspect, rest, plant, sleep. Every message validates |
| `terrain/` | `TerrainData` (heights in 0.5 m steps, surfaces, ponds, ramps, props) and the greedy heightfield mesher |
| `voxel/` | Grid DSL, AO greedy mesher, deterministic quantized GLB writer, asset source types |
| `pipeline/` | `build-assets.ts`: `assets/source/**/*.asset.ts` → GLB + `AssetManifest` (validated), terrain JSON |
| `render/island-scene.ts` | Renderer, lights, shadows, fog, adaptive DPR, frame loop |
| `render/entities.ts` | Entity → visual registry: placement (construction anchors are authoritative), growth and fill variants, cutaway, light hints, held items, scatter hidden under footprints |
| `render/creature.ts` | Clip from activity and visual speed (never from cosmetics), crossfades, gaze, blink, sprout droop by energy, fallbacks for missing clips |
| `render/camera.ts` | Elevated perspective three-quarter view by default, an ortho map bookmark, follow, cinematic drift. Everything eases |
| `render/materials.ts` | The one voxel material: vertex colours, flat shading, wind sway and emissive from `_fx`, moonlit night grade |
| `render/water.ts` | Sea and pond shader (depth tint, foam, voxel ripples, fog), sky dome |
| `render/props.ts`, `render/scatter.ts` | Instanced terrain props (forests, boulders) and seeded cosmetic scatter |
| `render/metrics.ts` | Frame interval, CPU and GPU-timer percentiles, draw calls, triangles, renderer string |
| `dev/` | Harness and HUD (original timber-and-parchment skin, CSS only) |
| `tools/capture.ts` | Review capture: screenshots, frame metrics, in-browser stream checks |
| `index.ts` | Public surface for Wave 1E |

## Rules this code keeps

- **No simulation in the renderer.** A held pose plays idle, never a walk. Gaze, blink, droop and sway are cosmetic. A visual never completes an action. The renderer's only randomness is blink timing.
- **Construction anchors win.** Grid-placed entities are positioned from `construction.anchor`, `footprint` and `rotation`. When `transform` disagrees, the registry warns once (the island fixture's cabin does: see the proposals).
- **Determinism where it matters.** Assets, terrain and scatter are pure functions of their sources and seeds, and `assets:check` fails on drift.
- **Missing art never hides an entity.** An unknown or failed asset becomes a translucent magenta box sized from the manifest bounds.

## Verification

| Command | What it checks |
| - | - |
| `pnpm --filter @symbios/web exec vitest run src/scene` | Fixture cursors and decisions, no teleport (per-frame step ≤ catch-up cap), revision-gap and epoch-change hold then blend, drop and resume, day stream validity, poses on terrain, reconnect with skipped messages in ≤ 1 resync, mesher and GLB round trip, terrain pins |
| `pnpm --filter @symbios/web assets:check` | Runtime GLBs, manifest and terrain JSON match the sources byte for byte |
| `pnpm --filter @symbios/web capture` (dev server running) | Screenshots to `assets/captures/0b-review/`, frame metrics, the same stream checks in a real browser loop |

## Performance (measured)

From `pnpm --filter @symbios/web capture` on the development MacBook Pro (Apple M1 Max, Chrome, ANGLE Metal, 120 Hz display). Viewport 1600×900 at DPR 2 (3200×1800 drawing buffer), quality `high` (4096 shadow map). These numbers are **not** from the target M2 host; re-run the capture there.

| Shot | Interval p50 / p95 / p99 ms | CPU p50 / p95 ms | GPU p50 / p95 ms | Draw calls | Triangles |
| - | - | - | - | - | - |
| day-island | 8.3 / 9.1 / 9.3 | 0.6 / 1.3 | 5.5 / 10.2 | 70 | 1091k |
| day-creature-closeup | 8.3 / 9.1 / 9.3 | 0.5 / 1.4 | 3.1 / 5.7 | 100 | 1726k |
| dawn-cabin-cutaway | 8.3 / 9.1 / 9.3 | 0.5 / 1.2 | 3.1 / 6.1 | 45 | 1010k |
| dusk-pond | 8.3 / 9.2 / 9.3 | 0.5 / 1.1 | 3.3 / 6.1 | 48 | 1032k |
| night-island | 8.3 / 9.2 / 9.3 | 0.6 / 1.3 | 5.8 / 8.2 | 133 | 1819k |
| night-cabin | 8.3 / 9.3 / 9.4 | 0.6 / 1.4 | 3.4 / 5.2 | 107 | 1748k |
| map-ortho | 8.3 / 9.3 / 9.4 | 0.5 / 1.1 | 4.6 / 7.1 | 128 | 1818k |

The frame interval is vsync-bound at 120 Hz in every shot: p99 ≤ 9.4 ms, so no dropped frames in the measured windows. CPU time per frame is under 1.5 ms at p95. GPU time on a 5.8 Mpx buffer is 3–6 ms at p50. The whole-island views are the heaviest and vary between runs on the same machine: day-island GPU p95 measured 7.3, 7.5 and 10.2 ms across three runs (thermal state and background load), still inside the 8.3 ms frame budget at p50. Draw calls and triangles come from the sampled frame and include the shadow pass when that frame refreshed it (every other frame, or whenever the sun moves), so they swing between about 45 and 133 calls for the same view.

The capture loads the scene once before the first measured shot. Without that warm-up, the first shot (day-island) showed an interval p95 of 16.8 ms from cold caches and first-time shader compilation; with it, the same shot measures 9.1–9.3 ms. The full table (ten shots) is in `assets/captures/0b-review/report.json`.

Stream checks from the same run, in the real browser loop (creature tracked every frame for 14 s, or 9 s around a dropped socket):

| Stream | Phases | Resyncs | Largest per-frame step |
| - | - | - | - |
| `revision-gap` | live → resyncing → live → stale | 1 | 0.021 m in 9.4 ms (2.2 m/s, the catch-up cap) |
| `epoch-change` | live → resyncing → live → stale | 1 | 0.020 m in 9.1 ms |
| `island-walk` | live ⇄ stale (the fixture's 6 s gaps, see proposals C3) | 0 | 0.022 m in 9.9 ms (under the 2.4 m/s cap = 2 × the 1.2 m/s server speed) |
| day stream, socket dropped and resumed with missed messages | disconnected → connecting → live | 0 | 0.011 m |

The trailing `stale` in the fixture runs is expected: the fixtures end and stop sending. No run teleports. `report.json` also logs a "max speed" (step divided by the time between the tracker's callbacks), which reads higher (up to 9.9 m/s in `island-walk`): when a late callback is followed by a prompt one, the measured interval is a couple of milliseconds while the creature still moves one normal frame's step. The step sizes above are the meaningful bound: ≤ 0.022 m per frame, about 2.6 m/s at 120 Hz.

Budget levers, in order: shadow map size (`quality`), adaptive DPR (on by default, drops 0.25 steps below 30 fps), scatter density, and the forest instancing already in place. Triangle counts per asset are in the manifest.

## WebGL2 vs WebGPU/TSL

**Decision for 0B: stable `WebGLRenderer` (WebGL2).** Not measured: no WebGPU spike was run, so the trade-off below rests on documentation and our shader inventory, not benchmarks.

- **Compatibility.** WebGL2 runs in every desktop browser the observer targets. `WebGPURenderer` uses WebGPU where available and falls back to a WebGL2 backend otherwise, so switching would not lose reach. However, the three.js manual still describes the renderer as experimental, with possible missing features or lower performance than `WebGLRenderer` depending on the scene.
- **Port cost.** `WebGPURenderer` does not support `ShaderMaterial`, `RawShaderMaterial` or `onBeforeCompile`. That is exactly how our voxel material (`materials.ts`: sway, emissive, night grade) and the water and sky (`water.ts`) are written. Porting means rewriting those two files as node materials in TSL. Meshes, GLBs, the stream and everything else stay the same, because the material factory isolates shader code on purpose.
- **What WebGPU would buy here.** Compute-driven scatter and particles, cheaper many-light shading at night, and the new post-processing stack (SSGI would suit the diorama look). None of these is needed to hit the 0B bar. The scene is fill- and shadow-bound, not draw-call-bound: 45–133 calls.
- **Recommendation.** Stay on WebGL2 through Wave 1. Revisit with a time-boxed spike once `WebGPURenderer` leaves experimental status, or if we want SSGI-quality ambient light: port `materials.ts` and `water.ts` to TSL behind a flag, then compare GPU time with this capture tool.
