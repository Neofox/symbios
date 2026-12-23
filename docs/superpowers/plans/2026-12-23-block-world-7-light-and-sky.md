# Block world plan 7 — Light and sky: execution plan

**Date:** 23 December 2026 · **Design:**
[Light and sky](../specs/2026-12-22-block-world-7-light-and-sky-design.md),
direction approved by Jérôme on 22 December · **Branch:** `block-world-7`, cut
from `block-world-6`

**Goal.** Dusk at the cottage: the sun goes down, the shadows are long, and
the lantern's warm light falls through the windows and the open door onto the
grass.

**How it runs.** The design has Jérôme look at each part before the next one
starts. On the night of 22 to 23 December he asked for the plan to be carried
out while he slept ("feel free to continue and execute plan 7"). So the
sky with its clouds, and the lamps with the two models, are separate commits
with their own pictures, and each can be taken back.
Nothing was to merge before he had seen it, until he wrote later that night:
"Merge and push everything in main as you are doing them".

Only the viewer and two models change. The kernel, the contracts and the
island's blocks stay as they are.

## What the first pictures show

Five places at sunrise, noon, dusk and night, in clear weather and under a
grey sky ([look 0](../evidence/2026-12-23-plan7/look.md)):

1. Rain and clear weather look the same. Nothing in the viewer reads
   `cloud_cover` or `wind_speed`.
2. Dusk is dim and olive. The sun is dimmed twice: once by the low-sun keys,
   once by `daylight`, which falls with the sun too.
3. At night the house is dark, while its lantern lights the grass through the
   wall.
4. The sea stays bright blue at dusk.
5. The sun's shadows are whole and clean in every view. **No cascades.**

## Decisions, each open to a veto

| # | Decision | Why |
| - | - | - |
| D1 | The viewer takes the clouds back out of `daylight` before it lights the day: `daylight / (1 − 0.75 × cloud_cover)`. The rest is compared with what a clear sky gives at that sun height, so only a season or a sensor still dims the day. | The kernel already lets a quarter of the light through at full cover (`transmittedLight`). Without this, a low sun and a cloud each count twice. |
| D2 | A cloud's shadow takes 75% of the **sun's** light and none of the sky's. The covered share of the ground equals `cloud_cover`. | Averaged over the island this is exactly the kernel's law. There is no separate "overcast" dimmer. |
| D3 | The clouds are a function of simulated time, cover and wind alone. Three layers drift at fixed speeds (1.5, 4 and 9 m/s) and `wind_speed` sets their mix. | A drift added up from past winds would depend on when the viewer joined. The same moment must look the same after a seek. |
| D4 | When a replay or the lab runs so fast that shadows would streak, the pattern fades into its average. | Nothing flickers at 1,800×. |
| D5 | The wind comes from the west-south-west, always. | The world has no wind direction. |
| D6 | Six lamps at most are lit at once, the nearest to the view. Two of them can cast shadows. The six lights always exist, dark or not. | A fixed number of lights means no shader compiles when a lamp comes on. |
| D7 | A lamp under a roof is lit only if it has one of the two shadows. Farther ones keep their glowing glass but light nothing. A lamp outdoors beside a house gets a shadow that is left over. | No lamp shines out through a wall, and one beside a house does not shine in while a shadow is free. |
| D8 | The moonlit grade, which turns colours blue-grey at night, no longer touches what a lamp lights. | Lamplight on wood and grass came out grey. |
| D9 | The light of a lamp under a roof hangs higher than the lamp and half way between the walls, at most a quarter of its reach away. In the cottage that is the middle of the room, 2.75 m over the floor. | The lantern stands on the floor in a corner, below the window sills. From there, light could only leave the windows upward and never reach the grass, and it burned the two walls beside it. A real room's walls throw light back, which this viewer does not simulate. |
| D10 | Trees, bushes and grass cast no shadow in lamplight. Blocks, placed objects and creatures do. | They stand outside the walls, and leaving them out makes a lamp's shadow cheap. |
| D11 | The light of a low sun comes from a little higher than its disc, at most 11 degrees. | A sun on the horizon lights no level ground at all. |

## Tasks

- [x] **T1 Look first.** The pictures above, and the script that takes them.
  The frame and GPU times wait for a quiet machine (T7).
- [x] **T2 Sun, moon and sky.** `render/daylight.ts`: D1, more keys around
  dusk, the study's noon zenith and horizon. Water and fog follow.
  *Tests:* noon keeps the study's contrast; the sun's height alone sets a
  clear dusk; a cloud never dims twice; every value is continuous over a day.
- [x] **T3 Clouds.** New `render/clouds.ts`: the pattern, its drift and its
  uniforms (D2–D5). The voxel material and the water read it. Blocky clouds
  on the sky dome near the horizon. A grey sky greys the fog and the horizon.
  The day replay gets fair weather.
  *Tests:* the same moment gives the same clouds; the covered share equals
  the cover; no jump between frames; a fast replay fades; the shader patch
  still finds its place in three.js.
- [x] **T4 Lamps.** New `render/lamp-rig.ts` in place of the light per lamp:
  the fixed pool, shadows, redraw only when a block, a placed object or a
  creature in reach changes (D6–D8).
  *Tests:* no lamplight through a solid wall; light through a window and an
  open door; the budget holds; the number of lights never changes; a still
  room draws no shadow map again.
- [x] **T5 The two models.** The window's glass as its own part, see-through
  and casting no shadow. The lantern's reach and light source (D9). Rebuild
  the assets, record the home and workshop trips again and update their
  identities in one go. **Stop and tell Jérôme if a command, tick or event of
  either trip changes.**
- [x] **T6 Review.** Nine findings, all fixed with tests. The lamplight's later
  speed-up had no separate review.
- [x] **T7 Performance.** The five views of
  [plan 6's gate 8](../evidence/2026-12-21-plan6/perf-branch.md), plan 6's
  tip against this branch, alternating, on a quiet machine. Nothing more than
  20% slower, or Jérôme decides.
- [x] **T8 Records.** The look record with pictures by day, dusk, night and in
  rain, ADR 0026, the scene README, the roadmap and the wiki.
  `make test` and `make smoke`.
- [x] **T9 Jérôme's look.** Merged first, at his word; approved on 23 December.

## Not in this plan

Light that wakes or helps the creature, lightning, mirror-like water, new
lamps to craft, cutaways, a sun that follows the season.
