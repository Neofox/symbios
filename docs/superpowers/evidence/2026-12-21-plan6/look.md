# Plan 6 look check (Task 13)

**Date:** 21 December 2026 · **Status:** approved by Jérôme on 22 December 2026, with improvements allowed · **Branch:** `block-world-6` at `297e422`

The captures were taken in the Ardia browser, not with `pnpm --filter @symbios/web run capture`. That script drives Chrome through Playwright, which the operator's browser rule does not allow. They show the installed island from the `day` replay (`http://127.0.0.1:5173/?stream=day…`) and the recorded home trip in the lab viewer. Each is 1600 px wide.

## Captures (`captures/look-1/`)

| Capture | What it shows |
| - | - |
| ![](captures/look-1/island.png) | The island at mid-morning, `seek=118`. |
| ![](captures/look-1/home.png) | Home: cottage, garden, pond and yard (`home` bookmark). |
| ![](captures/look-1/cottage-day.png) | The cottage by day (`view=cottage`). |
| ![](captures/look-1/inside-follow-dawn.png) | Inside at dawn, with the follow camera and the level slice: the bed and the sleeper. |
| ![](captures/look-1/inside-follow-night.png) | The same at night (`seek=5`): the cut walls hide the sleeper from the low follow camera. |
| ![](captures/look-1/watchtower.png) | The watchtower ruin on its plateau. |
| ![](captures/look-1/ruin-wall.png) | The ruin wall the home trip salvages (x 224–229, z 158). |
| ![](captures/look-1/boulders-spine.png) | Boulders on the stone spine after the cover rule. |
| ![](captures/look-1/sea-stacks-arch.png) | Sea stacks and the arch on the east headland. |
| ![](captures/look-1/altar-stone-circle.png) | The altar, now blocks, among the standing-stone props. |
| ![](captures/look-1/home-trip-tower-ladders.png) | Home trip, tick 39,300: the 14-rung line up the tower, the creature on top. |
| ![](captures/look-1/home-trip-tower-top.png) | The same from the south. |
| ![](captures/look-1/home-trip-eave-ladder.png) | Home trip, tick 40,930: replacing an eave from a ladder on the cottage front. |

## Points raised for the look

1. **The slice and the sleeper.** The cut sits 4 blocks above the creature's feet. When it lies in bed, 2 m of wall stays, and at night the low follow camera sees only walls. Options: cut at the creature's head height for its pose (lower when lying), a lower fixed cut, or raise the follow camera while sliced.
2. **The cottage is tall.** It is 15 blocks (7.5 m) on an 8 × 10 footprint; the old cabin model was 4.6 m. The study's door ratio sets the height: a 5.5-block door needs a 6-block doorway and walls of 7 blocks or more.
3. **The boulders are small.** The cover rule left out 56 cells across 12 stamps. One boulder keeps 1 of its 6 cells, five lose about half and one a quarter. On the stone spine they read as one- or two-block lumps.
4. **The altar is a plain slab.** It is two layers of cut stone among standing stones that are still fine-voxel props.
5. **Cottage details:**
   - the door and window jambs are drawn as corners, so the front is mostly dark timber;
   - the plank floor is one flat colour;
   - the ridge cap is pale cream.
6. **The watchtower plateau cannot be reached on foot.** It is ringed by cliffs of three blocks or more, so the home trip places three ladders up the east cliff first.
7. **Flora density** is unchanged from ADR 0015 and only needs confirming.

## Jérôme's answer

22 December 2026: "looks good, but if you have ways to improve it you can go for it"

The look is approved. The improvements taken up are the ones proposed with the question: a lower cut while the creature lies down, a lighter cottage front, a floor that reads as boards, and a stepped altar. The boulders and the cottage's height stay as they are. The question did not ask him to confirm flora density again, so ADR 0015 simply stands.

## Improvements (Task 13b, 22 December 2026)

`captures/look-2/` repeats the look-1 framings on the improved tree, and adds `inside-floor-day.png`. The island captures hold the replay at 0.02× speed. The day ones are held at the time look-1 was taken, so the light matches. The inside ones are held at `seek=5` and `seek=30`, while the creature sleeps.

| Change | Before | After |
| - | - | - |
| **Sleeper:** while the followed creature sleeps, walls are cut 1 m over its feet instead of 2 m. When a cut is drawn has not changed. | ![](captures/look-1/inside-follow-night.png) | ![](captures/look-2/inside-follow-night.png) |
| **Cottage front:** the jambs and sills of the wattle openings are a limewashed grey (`study_clay_5`) instead of the dark post tone. | ![](captures/look-1/cottage-day.png) | ![](captures/look-2/cottage-day.png) |
| **Floor:** planks show their boards from above, near only. They drew one flat top-edge tone. | none taken | ![](captures/look-2/inside-floor-day.png) |
| **Altar:** a cut-stone base with a narrower slab on it, in the same 4 × 2 × 2 box. | ![](captures/look-1/altar-stone-circle.png) | ![](captures/look-2/altar-stone-circle.png) |

The altar changes the export: its fingerprint is now `0a934a588af3a329` (was `066625d21cbeeda4`). `worlds/island` is unchanged. The [home trip](home.md) keeps its 92 commands and its events, with new bundle, run and state hashes.

## The bubble (Task 13c, 22 December 2026)

Jérôme on the cutaway: "the cut is kinda trash instead why not only cutting "around" the creature like a transparent bubble"

The level slice is gone. While the creature is indoors, a round, soft-edged hole centred on it opens in the roof and walls between it and the camera. The rest of the house stays whole, and so do the floor, the bed and the walls behind the creature. Shadows are unchanged, so the room keeps its own light.

`captures/look-3/` was taken in Ardia on the `day` replay held at 0.02× speed, at twice the pixel density, then scaled to 1600 px wide.

| Capture | What it shows |
| - | - |
| ![](captures/look-3/inside-follow-night.png) | Asleep at night, `seek=5`, follow camera. Compare [look-2](captures/look-2/inside-follow-night.png). |
| ![](captures/look-3/inside-follow-dawn.png) | Asleep at dawn, `seek=30`, follow camera. |
| ![](captures/look-3/inside-walking-day.png) | Walking in, `seek=325`. The replay is only indoors at dawn, dusk and night, so the page's clock was set to mid-morning for this capture. |
| ![](captures/look-3/cottage-other-yaw-day.png) | The same moment and clock from the door side, yaw −2.49. |
| ![](captures/look-3/cottage-other-yaw-night.png) | Asleep at night, `seek=5`, from the door side. |

## The bubble, second version (Task 13d, 22 December 2026)

Jérôme on the first bubble: "not working very well". His screenshot shows the view after a drag: the hole stayed at the screen centre with the creature at its rim, the table was sliced open, the rim was a grid of dots, and the room was nearly black.

| Point | Now |
| - | - |
| **Centre** | The hole belongs to the creature. It opens round its drawn body while it is indoors, followed or not, wherever the camera looks. |
| **Furniture** | Never partly cut. It stays whole, and fades as a whole only when it covers most of the creature. Only walls, roof, door and windows get the round hole. |
| **Rim** | One clean, antialiased edge instead of a dotted band. |
| **Light** | What is seen through the hole into a room is lit a little more. Nothing outside the hole changes. |
| **Doorway** | The hole opens on the doorstep and stays open until the house no longer hides the creature. |

`captures/look-4/` was taken in Ardia on the `day` replay held at 0.02× speed, at twice the pixel density, then scaled to 1600 px wide. The sweep is a contact sheet, and the crop is not scaled.

| Capture | What it shows |
| - | - |
| ![](captures/look-4/dragged-before.png) | The reported view on the first version: `seek=5`, `rig.orbit(2.6, -0.05)`, `rig.pan(-0.12, 0)`. |
| ![](captures/look-4/dragged-after.png) | The same view now. |
| ![](captures/look-4/inside-follow-night.png) | Asleep at night, `seek=5`, follow camera. Compare [look-3](captures/look-3/inside-follow-night.png). |
| ![](captures/look-4/inside-follow-morning.png) | Awake by its bed early in the morning, `seek=38`. |
| ![](captures/look-4/inside-follow-day.png) | The same moment with the page's clock set to midday, since the replay is only indoors at dawn, dusk and night. |
| ![](captures/look-4/doorstep-from-behind.png) | Walking out, `seek=43.9`, seen from behind the house, which hides the doorway. |
| ![](captures/look-4/orbit-sweep-night.png) | A full turn in steps of 30° at pitch 0.25 (first two rows) and 1.0, following, `seek=5`. The creature is in the hole in all 24, and in the 24 of the same turn after the drag above. |
| ![](captures/look-4/rim-dpr2-crop.png) | The rim at device pixels, pixel ratio 2. |

## Animations (Task 13e, 22 December 2026)

The creature slept sitting on the floor beside its bed, slumped forward. It now lies in it, and most actions have their own clip. Everything is drawn from the state the server already sends. The creature's own position, and picking it, stay on the server's.

- **Bed and seats:** asleep, the drawn body eases onto the bed its sleep names, in line with it, and back on waking. If the target is unknown, it uses the bed it stands beside. With no bed, it lies on the ground. A rest on a stool or a bed sits on it; a rest on the ground is unchanged.
- **Ladders:** one loop of `climb` is one block of rungs, so paws and boots keep their rungs at any speed, up or down. Between moves it clings, and it digs, builds and lifts from a rung with one paw.
- **Waking:** `wake` plays once, and any order cuts it short. In the home trip the next command comes two ticks after waking, so only its start shows.
- **Tired:** below 0.3 energy the idle pose slumps. Neither recorded trip gets that low.

`captures/animations/` was taken in Ardia at twice the pixel density, then scaled to 1600 px wide. The home and workshop trips were paused in the lab viewer, and most clips were then held at a telling moment of their loop. `sleep-night.png` and `wake.png` come from the `day` replay.

| Capture | What it shows |
| - | - |
| ![](captures/animations/sleep-day.png) | `sleep`, by day. Home trip, tick 30,000. |
| ![](captures/animations/sleep-night.png) | `sleep`, by night. `day` replay, `seek=5`. |
| ![](captures/animations/wake.png) | `wake`, the stretch beside the bed at dawn. `day` replay. |
| ![](captures/animations/climb.png) | `climb` on the watchtower's ladders. Home trip, tick 38,885. |
| ![](captures/animations/cling.png) | `cling`, still on a rung. Home trip, tick 40,892. |
| ![](captures/animations/ladder-work.png) | `ladder_work`, digging the eave from the ladder. Home trip, tick 40,905. |
| ![](captures/animations/dig.png) | `dig`, a strike at the floor. Home trip, tick 40,577. |
| ![](captures/animations/dig-ahead.png) | `dig_ahead`, for a block more than half a metre over its feet: a step back and a swing from the shoulder. Home trip, tick 40,465. |
| ![](captures/animations/build.png) | `build`, pressing a floor block home. Home trip, tick 40,600. |
| ![](captures/animations/build-ahead.png) | `build_ahead`, the same into the wall. Home trip, tick 40,490. |
| ![](captures/animations/pick-up.png) | `pick_up`, both paws on the table's edge. Home trip, tick 40,550. |
| ![](captures/animations/sit.png) | `sit`, on the stool at the workbench. Workshop trip, tick 71,321. |
| ![](captures/animations/tired.png) | `tired`. Workshop trip, tick 9,000, with the page's energy set to 0.2 for this capture (the trip has 0.74). |

The new clips change the asset catalog, so the bundle and every hash that includes it moved. The commands, ticks, cursors and events of the [home trip](home.md), the [workshop trip](../2026-12-15-w6/trip.md) and the [crops walk](../2026-12-15-pre-w6/walk.md) did not.

## Final captures (Task 15, 22 December 2026)

`captures/final/` was taken in Ardia at `20be952`, with the second bubble and the new clips together, at twice the pixel density, then scaled to 1600 px wide. The first 13 repeat the look-1 framings with the camera calls and replay times of look-2. The home trip is `~/symbios-lab/plan6/fix-home-head` and the workshop trip `~/symbios-lab/plan6/task13e/trip-2`. All lab pictures use the lab's inspection lighting. The sheets of turns, zoom and doors are a selection of small tiles.

**Against look-2:** in the eight outdoor framings of the `day` replay, 0.3% to 1.3% of the pixels differ by more than 10 levels in 255, as one-pixel smoothing along block edges. After a 2-pixel blur at most 0.01% still do, so no shape or colour changed. In the three home-trip framings only the creature's pose and the panel text differ. Against look-1, compared by eye, the only other changes outdoors are the approved trim and altar.

| Capture | What it shows |
| - | - |
| ![](captures/final/island.png) | The island at mid-morning. Unchanged. |
| ![](captures/final/home.png) | Home: cottage, garden, pond and yard. Unchanged. |
| ![](captures/final/cottage-day.png) | The cottage by day, with the grey trim. |
| ![](captures/final/inside-follow-dawn.png) | Asleep in the bed at dawn, `seek=30`, default follow camera: the hole is round the sleeper, but the camera looks at the top of its head. |
| ![](captures/final/inside-follow-night.png) | The same at night, `seek=5`. The head reads as a grey box. |
| ![](captures/final/watchtower.png) | The watchtower ruin. Unchanged. |
| ![](captures/final/ruin-wall.png) | The ruin wall the home trip salvages. Unchanged. |
| ![](captures/final/boulders-spine.png) | Boulders on the stone spine. Unchanged. |
| ![](captures/final/sea-stacks-arch.png) | Sea stacks and the arch. Unchanged. |
| ![](captures/final/altar-stone-circle.png) | The stepped altar. |
| ![](captures/final/home-trip-tower-ladders.png) | Home trip, tick 39,300: the ladder line up the tower, the creature on top. |
| ![](captures/final/home-trip-tower-top.png) | The same from the south. |
| ![](captures/final/home-trip-eave-ladder.png) | Home trip, tick 40,930: replacing the eave from the ladder, now with the `ladder_work` clip. |
| ![](captures/final/inside-dragged-night.png) | Asleep at night after the drag Jérôme reported, `rig.orbit(2.6, -0.05); rig.pan(-0.12, 0)`: the hole is round the body in the bed. |
| ![](captures/final/climbing-tower-ladders.png) | Home trip, tick 38,997: climbing the tower's ladders. |
| ![](captures/final/digging-eave-from-ladder.png) | Home trip, tick 40,905, with the clip held at the start of its loop: digging the eave from the ladder. The paw strikes the wall at chest height, while the tile is 2 to 2.5 m over its feet. |
| ![](captures/final/sitting-on-stool.png) | Workshop trip, tick 71,321: sitting on the stool at the workbench. |
| ![](captures/final/turn-asleep-night.png) | A full turn round the sleeper in steps of 30°, `seek=5`, pitch 0.25 (first two rows) and 1.0. It is visible in 24 of 24. In two of them, 0° and 30° at the low pitch, only the top of its head shows. |
| ![](captures/final/turn-asleep-day.png) | The same turn by day, home trip, tick 30,000: 24 of 24. |
| ![](captures/final/zoom.png) | View heights 2.2, 3, 6, 9, 13 and 20 m, from yaw 0.45 and −2.49, by day (first two rows) and at night: 24 of 24. |
| ![](captures/final/door-out.png) | Walking out, home trip, from tick 36,194 in steps of four: from behind (three rows), the front and the side. |
| ![](captures/final/door-in.png) | Walking in, ticks 40,510 to 40,534: from behind, the front and the side. Before the doorstep, the house hides the creature from behind. |
| ![](captures/final/problem-hole-edge-outside.png) | **Problem.** Tick 36,250, from behind (yaw 0.45, pitch 0.48, 7 m): outside, one block down, the hole has a straight edge that hides about a third of the creature, and a second piece shows the inside of the house. Tick by tick (pitch 0.6, 8 m) the edge touches the creature from 36,250 to 36,257, less each tick: up to 0.8 s. |
| ![](captures/final/problem-corner-post.png) | **Problem.** Tick 36,194, from the side (yaw 1.57): the corner post hides half of the creature as it reaches the door. |
