# Plan 4 proof: digging and building, 10 December 2026

This folder holds the evidence for Plan 4, Task 11. It records the live gate: two viewers apply a scripted dig, gathers, a clear and a wall as they happen and agree with the runtime, and each recorded edit is drawn within two frames. The world-side gates (conservation, the fixture chain and the island script) are Go tests, listed under [Commands run](#commands-run).

Every number here comes from the development machine, an **Apple M1 Max**. The M2 host is not reachable, so neither gate is established on the M2.

## Verdicts

| Gate | Result | Verdict |
| - | - | - |
| Two live viewers apply every edit of the dig-and-build script and agree with the runtime, with no reload after the baseline | 8 of 8 edits applied live by both viewers, 0 reloads, 1 download each, fingerprints and block revision equal to the snapshot | **Pass** (M1 Max) |
| Each recorded edit is drawn within 2 frames (`capture --edit`, `build-a-wall`) | frames 1, 1, 1, 1 | **Pass** (M1 Max, 60 Hz) |
| Restart convergence (plan 3's live check, kept) | both viewers on the new epoch 861 and 844 ms after the restart | **Pass** |

## Setup

| | |
| - | - |
| Machine | Apple MacBook Pro, Apple M1 Max. Chrome's renderer string is "ANGLE (Apple, ANGLE Metal Renderer: Apple M1 Max, Unspecified Version)". **This is not the M2 host.** |
| Browser | Google Chrome, headed, through playwright-core |
| Code | `7fa4e7c` (the live check and the script), on `block-world/base` |
| Background load | the one-minute load average was 2.75 before the live check and 4.45 before the capture. A foreign process may hold one core; it was left alone. |
| Servers | the live check starts its own runtime and Vite server on free loopback ports (57279 and 57280 in the run below). The capture used a Vite dev server on port 5341, because port 5173 may belong to an unrelated process. Every process was stopped afterwards. |

## Live check: two viewers and the dig-and-build script

```sh
pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts
```

**Result: pass.** Exit 0, 0 failures, 0 console errors (0 expected while the runtime was down). The run took 47.8 s.

The check:
- builds `./cmd/runtime` and starts it with `SYMBIOS_COMMAND_FILE=scripts/examples/dig-and-build.json` and `SYMBIOS_TIME_SCALE=4`, with no operator configuration;
- starts a Vite dev server whose `/v1` proxy (WebSocket included) points at it;
- opens the live page in two independent browser contexts. An init script subscribes to each page's `BlockSync` the moment the page assigns `window.symbios`, in the task that starts its socket, so every publication is recorded, the baseline included.

| | Viewer A | Viewer B | Runtime |
| - | - | - | - |
| First epoch, before the script's first edit | live, ready, `3e5df26d335c01ad` recomputed from all 5,120 chunks (270 ms) | same (274 ms) | `ep_1mj01ybcahwav2fj5v9r`, revision 0, `3e5df26d335c01ad` |
| Baseline publication | event 3 | event 3 | first `blocks_changed` is seq 10, tick 1,222 |
| Readiness margin | | | both viewers were ready 28.7 s before the first `blocks_changed` |
| Script | | | 15 of 15 commands completed, 70 events, 8 `blocks_changed` (gather 10 and 15, dig 20, clear 43, build 53, 58, 63 and 68) |
| Publications after the baseline | `edit` at 10, 15, 20, 43, 53, 58, 63, 68 | same | |
| Reloads after the baseline | 0 | 0 | |
| Block downloads | 1 | 1 | |
| After the script and one heartbeat (2.5 s wait) | live, block revision 68, store and recomputed fingerprint `fccd4eefec60d385` | same | revision 68, `fccd4eefec60d385`, event cursor 70; unchanged when read again after the viewers |
| Cleared scenery: sync store, drawn store, `/blocks` | `scn_000232`, `scn_000232` | same | `scn_000232` |
| `PropField.stats().hidden` | 1 | 1 | 1 cleared |
| Runtime stopped (SIGTERM) | disconnected | disconnected | |
| New process, same port, 210 ms later | | | `ep_8cg61mkagdegnmdr776x`, revision 0, `3e5df26d335c01ad` |
| Converged on the new epoch | 861 ms after the restart | 844 ms | |
| New epoch: downloads, fingerprint, cleared, hidden | 2, `3e5df26d335c01ad`, none, 0 | same | none cleared: the new process starts the script again, and its first edit is about 30 s away |

Console errors: none, in either viewer, while running or during the outage.

The report and one screenshot per viewer and phase (first epoch, after the script, new epoch) went to the untracked `apps/web/.captures/live-blocks/`. They are not committed.

## Edit frames: `capture --edit`

```sh
(cd apps/web && pnpm exec vite --port 5341 --strictPort --host 127.0.0.1)   # in another terminal
pnpm --dir apps/web run capture -- --edit --base http://127.0.0.1:5341
```

The brief's command is `pnpm --dir apps/web run capture -- --edit`, which defaults to `http://127.0.0.1:5173`. The run used its own server on port 5341 through `--base`, because port 5173 may belong to an unrelated process.

**Result: pass.** Exit 0, 0 page errors, 234 requests and 0 request violations. Viewport 1600 × 900 at DPR 2, 60 Hz display.

The capture replays the recorded `build-a-wall` stream through the real decoder, `BlockStore.applyChange` and the scene's publication path (V3). It counts animation frames from the one that received the publication to the one whose render first draws the edit, inclusive: 1 means the publication frame's own render drew it. Its budget is 2.

| Edit seq | Cell | Frames | Publication → drawn | `publish edit` | Terrain mesh | Chunks queued | Region meshes replaced |
| - | - | - | - | - | - | - | - |
| 42 | (255, 18, 255) | **1** | 19.2 ms | 5.7 ms | 2.6 ms | 4 | 8 (fine and coarse `3_3`, `3_4`, `4_3`, `4_4`) |
| 44 | (256, 18, 255) | **1** | 21.7 ms | 3.6 ms | 1.5 ms | 4 | 8 |
| 46 | (255, 18, 256) | **1** | 16.1 ms | 1.2 ms | 1.5 ms | 4 | 8 |
| 48 | (256, 18, 256) | **1** | 22.2 ms | 2.2 ms | 1.8 ms | 4 | 8 |

- `publish edit` is the scene's span for the publication: ground, water, contacts, shadow ground and fireflies. Its parts for edit 42 were ground 1.9, water 1.8, contacts 0.8, shadow ground 0.4, fireflies 0.2 and terrain publish 0.3 ms.
- Terrain mesh is the `symbios:terrain mesh` span inside the edit's window, within the 4 ms edit budget.
- Final state: sync `live` at event 49, block revision 48, 1 download, and the drawn store is the sync's.

The report went to the untracked `apps/web/.captures/edit/report.json`.

## Commands run

| Command | Result |
| - | - |
| `go test ./internal/world/ ./internal/runtime/ ./cmd/runtime/ -run 'Conserved\|MockedMind\|DigAndBuildScript' -count=1 -v` | PASS, all three. `TestMockedMindDigsAndBuilds`: 120 ticks, 133 frames, 11 events, `blocks_changed` seqs 4 and 9. `TestDigAndBuildScriptCompletes`: 1,632 ticks; `blocks_changed` build 4, clear 1, dig 1, gather 2; oak arrival 1.5 m; the walker ends at (54.25, 6, −70.25). |
| `make smoke` | PASS: 15 commands completed in 15.3 s at time scale 10; `blocks_changed` gather 2, dig 1, clear 1, build 4; `scn_000232` cleared in `/blocks`; snapshot revision 68 = last `blocks_changed`; `/blocks` and snapshot fingerprint `fccd4eefec60d385`; the stream's heartbeat matches it |
| `pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts` | pass, exit 0 |
| `pnpm --dir apps/web run capture -- --edit --base http://127.0.0.1:5341` | pass, exit 0, frames 1/1/1/1 |

`make ci`, the web build and the asset and fixture checks are recorded in the Task 11 report.

## Not measured or skipped

- **The M2 host.** It is not reachable. Every number above is from the M1 Max, and neither gate is established on the M2.
- **One run each.** The live check and the capture ran once. No spread is given.
- **No live edit frame count.** The two-frame gate is measured on the recorded `build-a-wall` stream. The live check counts publications and compares state; it does not time frames.
- **Screenshots** are left in untracked scratch. The plan 4 gate is not a look gate.
