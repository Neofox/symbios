# The workshop in the viewer · re-recorded 19 December 2026

The creature left a firing kiln to make a loom, then came back for one
charcoal. All five shots follow load `cmd_trial0099` in kiln
`ent_000005` in the [re-recorded island trip](trip.md). The flame at
night, the three stages of the same crops, the axe, the shelter and the
southwest shower come from the same recording. The record of the first
island is kept [below](#pre-w22-record--16-december-2026).

**These shots predate block world plan 6.** The films, stills, event numbers,
cursors, fingerprints and run digest on this page belong to the recording of
19 December. The [trip](trip.md) was recorded again on 22 December with the
same commands and ticks, but other event numbers and hashes. The viewer
check was not rerun on it.

## Reproduce the views

Use an absolute `run_dir` with the verified `trip` from the
[recording procedure](trip.md#reproduce-and-verify) and a new `views`
directory name. The
[check](../../../../apps/web/src/scene/tools/check-workshop.ts) needs
local Chrome, the pinned toolchain and installed web dependencies. It
builds both Go programs, starts loopback services, runs the live check
with a temporary file store and then opens the private recording. The
programs stop and the temporary store is removed on exit.

```sh
pnpm --dir apps/web exec node src/scene/tools/check-workshop.ts --results "$run_dir/trip" --out "$run_dir/views"
```

On 19 December this exited 0 after 155 s. Manual playback works as in
the first record below: `go run ./cmd/worldlab view -case workshop
-results "$run_dir/trip"` and the lab viewer on port 5174.

The recording uses the [committed commands](commands.jsonl), seed
20261207, through tick 7,215,708, its last checkpoint. Its run digest is
`96225189142bbef19b08233ee848de735a72a723c6ff3876c9c4a13a8492d7ac`, the
same as the trip's of 19 December.

## One batch, five shots

The command paid one log and two twigs for `recipe.charcoal_twig`.
The station events were load 796 at 71,560, ready 873 at 72,160 and
collection 883 at 72,339. The due transition happened during wait
`cmd_trial0111`. Pickup `cmd_trial0113` named the original load at
72,329. The creature finished with one `material.charcoal` and the kiln
was idle again.

| Source WebM | Ticks inclusive | What to watch | Camera target x, y, z | Yaw, pitch | Height | Frames |
| --- | --- | --- | --- | --- | ---: | ---: |
| 01-load | 71,539–71,579 | Load, orange fire, walk away | 1.10, 7.48, 2.49 | 0.53, 0.31 | 3.27 | 128 |
| 02-bench | 71,599–71,630 | Work at the bench, finish loom | 0.45, 7.47, 2.47 | −2.09, 0.36 | 3.18 | 99 |
| 03-loom | 71,647–71,668 | Place the loom at 71,660 | 0.35, 7.41, 2.92 | 1.08, 0.48 | 3.45 | 69 |
| 04-ready | 72,152–72,168 | Turquoise band appears on the kiln | 1.15, 7.41, 2.68 | 0.86, 0.47 | 3.65 | 52 |
| 05-collect | 72,316–72,339 | Walk back, collect, idle kiln | 1.22, 7.43, 2.68 | 0.69, 0.40 | 3.56 | 95 |

The cameras are the first record's, raised 5.5 m with the home pad.
Those that follow the kiln also moved 0.25 m along +z, as the kiln now
stands 0.5 m further along +z. Inside each cut the clock ran at 1×, with a 0.6 s hold
after pickup. The cuts omit time, including the mill placement at
71,752. Every tick in each range appeared in the traces. The creature
moved from (1.25, 6.5, 2.25) at the kiln to (0.25, 6.5, 3.25) at the
bench and returned from (1.25, 6.5, 3.25).

Each shot took about 6% longer than its ticks at 1×, for example
4,252 ms for 40 ticks. The machine was busy (one-minute load average
43–96) with other island recordings. The decoded frame counts are
therefore about seven above the first record's.

## What the stills show

The local `views` directory contains each PNG as `name-tick.png`, the
cameras and readings in `stills.json` and the client comparisons in
`report.json`. No still raised a warning.

| Still | Tick | Check |
| --- | ---: | --- |
| day | 71,607 | The craft animation for loom `cmd_trial0101` faces a picked workbench rotated one quarter turn. The kiln is firing. Daylight 0.352. Same camera as 02-bench. The pale ground is snow, laid around the pad between ticks 30,000 and 48,000 and gone by 120,000. |
| firing | 71,618 | The reverse angle shows the lit opening while the creature still works at the bench. |
| ready | 72,160 | The picked kiln has changed colour. The still `ent_000004` is processing its own load. |
| night | 7,215,700 | The last wall is up. The creature waits (`cmd_trial0297`) at (0.75, 6.5, 2.75) beside torch `ent_000012`, which picks correctly and has light intensity 2. Daylight 0; the trip index gives this wait 300‰ work light. Camera (0.85, 7.55, 2.75), yaw 1.05, pitch 0.40, height 3.30. At 7,215,640 the creature was still walking back, about 6 m from the torch. |
| sprout | 3,117,000 | Two flax and one wheat emerge on the tilled bed. The creature sleeps just south of it at (4.25, 5, 12), so the camera looks from the north-west. |
| young | 4,062,000 | The same three owners have grown at the same camera position. |
| mature | 6,087,000 | The private sample, browser plant store and visible instances agree on owners `scn_001512` through `scn_001514` at all three stages. The probe at (264, 26, 278) reads tilled soil. |
| axe | 6,132,501 | During clear `cmd_trial0215` of the pine at (−27.5, 7.5, 3.75), the tool grip meets the animated right hand within 10⁻¹⁴ m. This checks attachment only. |
| shelter | 6,134,308 | The creature stands at (−5.25, 6.5, 5.25) under the thatch roof, whose top the check reads at height 9, more than 2 m above the floor at 6.5. The dyed cloth `ent_000009` and the window `ent_000008` both pick correctly. |
| rain | 6,215,000 | Southwest rain at 8 mm/h, 520 rain points and 250 mL of film on the thatch at (245, 33, 266), daylight 0.366. The creature is asleep by the oak. A scan of that roof every 3,000 ticks from 6,134,400, just after it was built, to the end found no other daylit rain; this shower fell from 6,213,000 to 6,215,999. The heavier showers in that span, 17 and 19 mm/h, fell after dark. |

## Two clients across a restart

Two isolated Chrome contexts joined before the bench appeared. All 17
[bootstrap commands](../../../../scripts/examples/workshop.json)
completed. The runtime checkpointed every 120 ticks. On restart it
restored checkpoint tick 3,960 with 84 events and replayed none. The two
open clients reconnected automatically.

| Live comparison | Epoch | Browser ticks | Cursor | Runtime and both drawn stores |
| --- | --- | --- | ---: | --- |
| Before shutdown | `ep_t5d7b7fxmjwvzpm2azvb` | 3,948 and 3,947 | 84 | `3f351031054c5fe5` |
| After reconnect | `ep_j47b3mytk9e36tktcase` | 3,971 and 3,971 | 85 | `3f351031054c5fe5` |

Both clients matched the bench and stool projections against each
runtime snapshot. The public runtime returned 404 for the private start,
fields and vegetation paths.

For occupied stations, one private client advanced from tick 72,159 to
72,160 in epoch `ep_0tmerhs51fb3ayvb7bx9`. Another opened the 72,160
checkpoint in `ep_4qk8eaawrvmh41eqmfae`. Both matched cursor 873, the
checkpoint's own cursor, viewer fingerprint `1deead90957729b7` and every
placed entity, including the ready kiln and still `ent_000004` running
load `cmd_trial0094` until 503,439. Both also reported a store fingerprint
of `1c05eda011d3a44d`. The two differed because the check recomputed the
drawn world without its snow, which lies on the island by then; the first
island had no winter, so it could not show this.

*Corrected 19 December (final review).* The check now hashes the store's
snow columns too, and asserts at 72,160 that each client's recomputed
fingerprint equals its store's and that the two clients' store
fingerprints agree. The rerun against the same trial exited zero in 117 s:
epochs `ep_x5qfjgnyw0azpyszgzks` (replayed) and `ep_nvhyvhnn9v5380k7jg67`
(restored), cursor 873, both fingerprints `1c05eda011d3a44d` on both
clients. Its live part reads `3f351031054c5fe5` for both fingerprints on
all four clients.

## Frame times

Chrome 159.0.8154.108 headless, ANGLE Metal, which named the GPU as
Apple M1 Max. 1280 × 720, pixel ratio 1. Each row measures 181 warmed
display frames at the still's tick. Times are ms, p50 / p95 / p99 for
interval and CPU, p50 / p95 for GPU. Draw calls and triangles are those
of the final sampled frame. The machine was busy, so these are not
comparable with the first record's.

| View | Interval | CPU | GPU | Draw calls | Triangles |
| --- | --- | --- | --- | ---: | ---: |
| Day | 16.7 / 16.8 / 16.8 | 0.8 / 1.3 / 1.4 | 1.29 / 2.06 | 128 | 517,444 |
| Night | 16.7 / 16.7 / 16.8 | 0.8 / 1.2 / 1.2 | 1.42 / 2.08 | 154 | 504,762 |
| Rain | 16.7 / 16.8 / 16.8 | 0.8 / 0.9 / 0.9 | 1.17 / 1.18 | 97 | 302,214 |

The probe counted no long frames in those samples.

## The illustrated guide

[Crafting recipes](../../../wiki/recipes.md) and the
[World Lab guide](../../../wiki/lab.md#the-workshop-by-day-and-night)
use these shots and stills. The film is built with the first record's
FFmpeg filter, from the new inputs:

```sh
v="$run_dir/views"
m=docs/wiki/public/media
ffmpeg -v error -n -i "$v/01-load.webm" -i "$v/02-bench.webm" -i "$v/03-loom.webm" -i "$v/04-ready.webm" -i "$v/05-collect.webm" \
  -filter_complex '[0:v]settb=1/30,setpts=N[a];[1:v]settb=1/30,setpts=N[b];[2:v]settb=1/30,setpts=N[c];[3:v]settb=1/30,setpts=N[d];[4:v]settb=1/30,setpts=N[e];[a][b][c][d][e]concat=n=5:v=1:a=0[out]' \
  -map '[out]' -an -r 30 -c:v libx264 -preset slow -crf 19 -pix_fmt yuv420p -movflags +faststart "$m/workshop.mp4"
ffmpeg -v error -n -i "$v/ready-72160.png" -frames:v 1 -q:v 2 "$m/workshop.jpg"
ffmpeg -v error -n -i "$v/day-71607.png" -frames:v 1 -q:v 2 "$m/workshop-day.jpg"
ffmpeg -v error -n -i "$v/night-7215700.png" -frames:v 1 -q:v 2 "$m/workshop-night.jpg"
```

`-n` refuses to overwrite; remove the old files first or use `-y`.

| Shot | WebM frames | MP4 frames |
| --- | ---: | ---: |
| Load | 0–127 | 0–127 |
| Bench | 0–98 | 128–226 |
| Loom | 0–68 | 227–295 |
| Ready | 0–51 | 296–347 |
| Collect | 0–94 | 348–442 |

| File | Bytes | Source |
| --- | ---: | --- |
| `workshop.mp4` | 1,962,430 | H.264 at 1280 × 720 and 30 fps, 443 frames, 14.767 s |
| `workshop.jpg` | 124,319 | Ready kiln, tick 72,160 |
| `workshop-day.jpg` | 178,520 | Loom assembly, tick 71,607 |
| `workshop-night.jpg` | 130,842 | Torchlight, tick 7,215,700 |

FFprobe decoded all 443 frames. The three JPEGs and a sample of film
frames from all five shots were looked at. The wiki's playback in
desktop and mobile layouts was not re-checked.

## Pre-W2.2 record · 16 December 2026

This is the first record, on the island of
[ADR 0020](../../../adr/0020-workshop.md) before the redesign. Its ticks,
cameras, command numbers and fingerprints do not hold on the current
island. Its trip is the [pre-W2.2 trip](trip.md#pre-w22-record--16-december-2026).
The wiki now uses the re-recorded shots and stills above.

The creature left a firing kiln to make a loom, then came back for one
charcoal. All five shots follow load `cmd_trial0100` in kiln
`ent_000005` in the [verified island trip](trip.md). The flame at night,
the three stages of the same crops and the southeast shower also come
from that recording. No separate weather run was necessary.

### Reproduce the views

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

### One batch, five shots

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

### What the stills show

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

### Two clients across a restart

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

### Frame times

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

### The illustrated guide · 16 December 2026

[Crafting recipes](../../../wiki/recipes.md) uses the five original
shots captured at `5811c181c7dd890df4b418f444b6a07e5e0d5b9c` on seed
20261207. These follow the same `cmd_trial0100` load through
`cmd_trial0114`. The [World Lab guide](../../../wiki/lab.md#the-workshop-by-day-and-night)
pairs two separate moments from that recording.

The WebM streams have one decoded frame per output frame, in the order
shown above. At a uniform 30 fps the 416 frames run for 13.867 s.
This preserves the normal pace within each shot to the nearest frame.
The cuts skip parts of the 80 s interval. The final hold remains in
the last shot. The original WebMs and per-frame traces stay under
`.data`. Frame numbers below start at zero and include both ends.

| Shot | WebM frames | MP4 frames |
| --- | ---: | ---: |
| Load | 0–120 | 0–120 |
| Bench | 0–93 | 121–214 |
| Loom | 0–63 | 215–278 |
| Ready | 0–48 | 279–327 |
| Collect | 0–87 | 328–415 |

Run from the repository root with the original `run_dir` and absent
destination files. FFmpeg 9.1 normalized the time base because the
first source advertised 60 fps for about four seconds of 30 fps footage.

```sh
v="$run_dir/views"
m=docs/wiki/public/media
rtk proxy ffmpeg -v error -n -i "$v/01-load.webm" -i "$v/02-bench.webm" -i "$v/03-loom.webm" -i "$v/04-ready.webm" -i "$v/05-collect.webm" \
  -filter_complex '[0:v]settb=1/30,setpts=N[a];[1:v]settb=1/30,setpts=N[b];[2:v]settb=1/30,setpts=N[c];[3:v]settb=1/30,setpts=N[d];[4:v]settb=1/30,setpts=N[e];[a][b][c][d][e]concat=n=5:v=1:a=0[out]' \
  -map '[out]' -an -r 30 -c:v libx264 -preset slow -crf 19 -pix_fmt yuv420p -movflags +faststart "$m/workshop.mp4"
rtk proxy ffmpeg -v error -n -i "$v/ready-73248.png" -frames:v 1 -q:v 2 "$m/workshop.jpg"
rtk proxy ffmpeg -v error -n -i "$v/day-72695.png" -frames:v 1 -q:v 2 "$m/workshop-day.jpg"
rtk proxy ffmpeg -v error -n -i "$v/night-5919285.png" -frames:v 1 -q:v 2 "$m/workshop-night.jpg"
```

| File | Bytes | Source |
| --- | ---: | --- |
| `workshop.mp4` | 1,826,021 | H.264 at 1280 × 720, no audio, index before video data |
| `workshop.jpg` | 105,574 | Ready kiln, tick 73,248 |
| `workshop-day.jpg` | 154,173 | Loom assembly, tick 72,695 |
| `workshop-night.jpg` | 145,479 | Torchlight, tick 5,919,285 |

FFprobe decoded all 416 frames. Visual review of a two-frame-per-second
sample and all three JPEGs confirmed the sequence and crops. Chrome
159 played the muted loop on the local wiki at 1440 × 1000 and in a
390 × 844 mobile viewport. Pause, resume and looping worked. With
reduced motion enabled the clip stayed on its poster at time zero until
manual play. Both layouts followed the charcoal recipe link and the
round trip from Recipes to World Lab. The schedule diagram and its
text both end with resources → workshop → actions.

#### Recheck after cleanup

Repeating the viewer check at `5791d9c` with a new output directory
reproduced the five shots and ten stills. Both live clients recovered
the bench and stool after a restart on checkpoint tick 5,520. Their
fingerprint was `d6eb689c3cc37a4d`. The two private clients matched
at cursor 781 with `08b4cb55e07537cb`. Day, night and rain each had
a 16.7 ms median interval and 16.8 ms p99 across 181 frames. No frame
exceeded 50 ms. The original captures remain the source of the guide.

The draw counts in the earlier table describe the final sampled frame.
The repeated daylight shot ended on 97 calls and 399,572 triangles,
and night on 91 and 213,392. A separate read-only probe sampled 181
frames per scene and grouped the renderer’s counts by
[shadow refresh](../../../../apps/web/src/scene/render/shadow-refresh.ts).
Both sets of counts occurred in each close-up.

| View | Cached shadow, calls / triangles | Refreshed shadow, calls / triangles | Frames refreshed |
| --- | ---: | ---: | ---: |
| Day | 97 / 399,572 | 171 / 734,582 | 66 |
| Night | 91 / 213,392 | 160 / 389,874 | 69 |
| Rain | 77 / 191,114 | 149 / 342,516 | 1 |
