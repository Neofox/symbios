# The workshop in the viewer · 16 December 2026

The creature left a firing kiln to make a loom, then came back for one
charcoal. All five shots follow load `cmd_trial0100` in kiln
`ent_000005` in the [verified island trip](trip.md). The flame at night,
the three stages of the same crops and the southeast shower also come
from that recording. No separate weather run was necessary.

## Reproduce the views

Use an absolute `run_dir` with the verified `trip` from the
[recording procedure](trip.md) and a new `views` directory name.
The [check](../../../../apps/web/src/scene/tools/check-workshop.ts)
needs local Chrome, the pinned toolchain and installed web dependencies.
It builds both Go programs, starts loopback services, runs the live
check with a temporary file store and then opens the private recording.
The programs stop and the temporary store is removed on exit.

```sh
rtk proxy pnpm --dir apps/web exec node src/scene/tools/check-workshop.ts --results "$run_dir/trip" --out "$run_dir/views"
```

For manual playback, run one command per terminal from the repo root.

```sh
rtk proxy go run ./cmd/worldlab view -case workshop -results "$run_dir/trip"
rtk proxy pnpm --filter @symbios/web dev --config src/scene/dev/lab.vite.ts --port 5174
```

Open [World Lab](http://127.0.0.1:5174/?stream=lab&quality=high&dpr=1),
enter a tick in **Go to tick**, press **Go**, and play at 1×. The captures
use `&inspection=0&hud=0` to show ordinary island lighting without the
Lab fill, field markers or controls. The private probe still measures
the scene. Default Lab lighting and the public viewer are unchanged.

The recording uses the commands at `6c1f8d9`, seed 20261207, through
tick 5,919,305. Its run digest was
`fb758f7e3354eabebaef11300164fa0f12c985ede1da6ed364081b73b21613a4`.
The viewer checks the indexed inputs against the installed bundle,
pins compressed checkpoint bytes at startup and checks the chosen
checkpoint again when opening a stream. It checks the restored state
hash, tick and event cursor before sending the first projection. Seeking
can resume at a recorded boundary and replay forward. Use
`verify-workshop` for the full trial audit.

## One batch, five shots

The command paid one log and two twigs for `recipe.charcoal_twig`.
The station events were load 723 at 72,648, ready 781 at 73,248 and
collection 789 at 73,427. The due transition happened during a wait.
Pickup `cmd_trial0114` named the original load at 73,417. The creature
finished with one `material.charcoal` and the kiln was empty.

| Source WebM | Ticks inclusive | What to watch | Camera target x, y, z | Yaw, pitch | Height | Frames |
| --- | --- | --- | --- | --- | ---: | ---: |
| 01-load | 72,627–72,667 | Load, orange fire, walk away | 1.10, 1.98, 2.24 | 0.53, 0.31 | 3.27 | 121 |
| 02-bench | 72,687–72,718 | Work at the bench, finish loom | 0.45, 1.97, 2.47 | −2.09, 0.36 | 3.18 | 94 |
| 03-loom | 72,735–72,756 | Place the loom at 72,748 | 0.35, 1.91, 2.92 | 1.08, 0.48 | 3.45 | 64 |
| 04-ready | 73,240–73,256 | Turquoise band appears on the kiln | 1.15, 1.91, 2.43 | 0.86, 0.47 | 3.65 | 49 |
| 05-collect | 73,404–73,427 | Walk back, collect, empty kiln | 1.22, 1.93, 2.43 | 0.69, 0.40 | 3.56 | 88 |

Perspective camera, metres and radians. Inside each cut the clock ran
at 1×, ten ticks per second, with a 0.6 s hold after pickup. The cuts
omit time, including the mill placement at 72,840. Chrome recorded
the WebGL canvas as VP9 at a requested 30 fps. The table counts decoded
video frames. The matching JSON files record each display frame with
its tick, action, position, animation, visible kiln variant and load.
Every tick in each range appeared in the traces. The creature moved
from (1.25, 1, 2.25) at the kiln to (0.25, 1, 3.25) at the bench and
returned from (1.25, 1, 3.25). The hat briefly overlaps the chimney
in projection during the return.

## What the stills show

The local `views` directory contains each PNG as `name-tick.png`,
the cameras and readings in `stills.json` and the client comparisons
in `report.json`. The ten stills and decoded samples at two frames per
second from all five clips were visually reviewed.

| Still | Tick | Check |
| --- | ---: | --- |
| day | 72,695 | The craft animation for `cmd_trial0102` faces a picked workbench rotated one quarter turn. Same camera as 02-bench. |
| firing | 72,706 | The reverse angle shows the lit opening while the creature still works at the bench. |
| ready | 73,248 | The picked kiln has changed colour. The still is processing its own load. |
| night | 5,919,285 | Torch `ent_000012` lights the face beside the pond at zero daylight. The picked torch has light intensity 2. Camera (0.91, 1.91, 2.80), yaw −2.46, pitch 0.50, height 4.20. |
| sprout | 507,000 | Two flax and one wheat emerge beside the window. |
| young | 1,491,000 | The same three owners have grown at the same camera position. |
| mature | 3,585,000 | Flowering flax and ripe grain. The private sample, browser plant store and visible instances agree on owners `scn_001479` through `scn_001481` at all three stages. |
| axe | 3,972,639 | During the pine clear, the tool grip meets the animated right hand within 10⁻⁶ m. This checks attachment only. The trunk obscures part of the swing. |
| shelter | 3,974,153 | The creature stands under the single projecting thatch block. The post and window partly hide it. The blue and gold dyed cloth and the window both pick correctly. |
| rain | 5,205,000 | Southeast rain at 27 mm/h, 678 rain vertices and 498 mL of film on the thatch at (257, 22, 266). The creature is asleep elsewhere. The [bed check](trip.md#stock-shelter-and-water) distinguishes covered from exposed ground. |

## Two clients across a restart

Two isolated Chrome contexts joined before the bench appeared. All 17
[bootstrap commands](../../../../scripts/examples/workshop.json) completed
at 16×. The runtime checkpointed every 120 ticks. On restart at 1×,
without resubmitting commands, it restored tick 5,400 and replayed
17 events to tick 5,464. The two open clients reconnected automatically.

| Live comparison | Epoch | Browser ticks | Cursor | Runtime and both drawn stores |
| --- | --- | --- | ---: | --- |
| Before shutdown | `ep_a1jtsr1fyd7svkp7gma0` | 5,474 and 5,475 | 84 | `d6eb689c3cc37a4d` |
| After reconnect | `ep_4j77vwwsrsmpg77ty81d` | 5,477 and 5,477 | 85 | `d6eb689c3cc37a4d` |

Each client recomputed its fingerprint from the drawn chunk cells,
wetness, water, props and plants. Placed entities are outside that hash.
Both clients separately matched the full bench and stool projections
against each runtime snapshot. The public runtime returned 404 for
the private start, fields and vegetation paths.

For occupied stations, one private client advanced from tick 73,247
to 73,248. Another opened the 73,248 checkpoint in a different epoch.
Both matched cursor 781, fingerprint `08b4cb55e07537cb` and every
placed entity, including the ready kiln and still `ent_000004` running
load `cmd_trial0095` until 504,527. A separate Go test compared the
ready snapshot with a cold replay and rejected a changed gzip header
even when the decompressed contents were intact.

## Frame times

Chrome 159.0.8154.59 headless, ANGLE Metal on Apple M2 Pro, 1280 × 720,
high quality and pixel ratio 1. Each row measures 181 warmed display
frames at a fixed tick with the render loop running. Times are ms,
shown as p50 / p95 / p99 for interval and CPU, p50 / p95 for GPU.

| View | Interval | CPU | GPU | Draw calls | Triangles |
| --- | --- | --- | --- | ---: | ---: |
| Day | 16.7 / 16.7 / 16.8 | 2.7 / 4.0 / 4.2 | 1.69 / 2.76 | 171 | 734,582 |
| Night | 16.7 / 16.7 / 16.8 | 2.9 / 4.3 / 4.9 | 2.01 / 3.00 | 160 | 389,874 |
| Rain | 16.7 / 16.8 / 16.8 | 2.5 / 3.0 / 3.3 | 1.29 / 1.42 | 77 | 191,114 |

No interval exceeded 50 ms in those samples. These short scene checks
exclude loading, seeking, reconnects and video encoding. See
[simulation cost](performance.md) for the paired forest days and replay.
