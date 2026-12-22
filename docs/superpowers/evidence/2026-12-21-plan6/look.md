# Plan 6 look check (Task 13)

**Date:** 21 December 2026 · **Status:** approved by Jérôme on 22 December 2026, with improvements allowed · **Branch:** `block-world-6` at `297e422`

The captures were taken in the Ardia browser, not with `pnpm --filter @symbios/web run capture`. That script drives Chrome through Playwright, which the operator's browser rule does not allow. They show the installed island from the `day` replay (`http://127.0.0.1:5173/?stream=day…`) and the recorded home trip in the lab viewer. Each is 1600 px wide.

## Captures (`captures/look-1/`)

| Capture | What it shows |
| - | - |
| ![](captures/look-1/island.png) | The island at mid-morning, `seek=118`. |
| ![](captures/look-1/home.png) | Home: cottage, garden, pond and yard (`home` bookmark). |
| ![](captures/look-1/cottage-day.png) | The cottage by day (`view=cottage`). |
| ![](captures/look-1/watchtower.png) | The watchtower ruin on its plateau. |
| ![](captures/look-1/ruin-wall.png) | The ruin wall the home trip salvages (x 224–229, z 158). |
| ![](captures/look-1/boulders-spine.png) | Boulders on the stone spine after the cover rule. |
| ![](captures/look-1/sea-stacks-arch.png) | Sea stacks and the arch on the east headland. |
| ![](captures/look-1/altar-stone-circle.png) | The altar, now blocks, among the standing-stone props. |
| ![](captures/look-1/home-trip-tower-ladders.png) | Home trip, tick 39,300: the 14-rung line up the tower, the creature on top. |
| ![](captures/look-1/home-trip-tower-top.png) | The same from the south. |
| ![](captures/look-1/home-trip-eave-ladder.png) | Home trip, tick 40,930: replacing an eave from a ladder on the cottage front. |

## Points raised for the look

1. **The cut and the sleeper.** The cut that showed the inside of the house left too much wall round the bed. It is gone since ([The cutaway](#the-cutaway)).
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

`captures/look-2/` repeats the look-1 framings on the improved tree. The replay is held at 0.02× speed at the time look-1 was taken, so the light matches.

| Change | Before | After |
| - | - | - |
| **Cottage front:** the jambs and sills of the wattle openings are a limewashed grey (`study_clay_5`) instead of the dark post tone. | ![](captures/look-1/cottage-day.png) | ![](captures/look-2/cottage-day.png) |
| **Floor:** planks show their boards from above, near only. They drew one flat top-edge tone. | none taken | ![](captures/animations/dig.png) |
| **Altar:** a cut-stone base with a narrower slab on it, in the same 4 × 2 × 2 box. | ![](captures/look-1/altar-stone-circle.png) | ![](captures/look-2/altar-stone-circle.png) |

The altar changes the export: its fingerprint is now `0a934a588af3a329` (was `066625d21cbeeda4`). `worlds/island` is unchanged. The [home trip](home.md) keeps its 92 commands and its events, with new bundle, run and state hashes.

## The cutaway

There is none: a house hides the creature. Plan 6 built three ways to see inside, and Jérôme turned each down on 22 December 2026. First a level slice, which cut everything above one height: "the cut is kinda trash instead why not only cutting "around" the creature like a transparent bubble". Then a round hole about the creature: "not working very well". Then the same hole made clean and lit: "I dont like much the look of the cut to see the creature... I think its more fun to just have to look for it where it is hidding". The code and its pictures are deleted.

## Animations (Task 13e, 22 December 2026)

The creature slept sitting on the floor beside its bed, slumped forward. It now lies in it, and most actions have their own clip. Everything is drawn from the state the server already sends. The creature's own position, and picking it, stay on the server's.

- **Bed and seats:** asleep, the drawn body eases onto the bed its sleep names, in line with it, and back on waking. If the target is unknown, it uses the bed it stands beside. With no bed, it lies on the ground. A rest on a stool or a bed sits on it; a rest on the ground is unchanged.
- **Ladders:** one loop of `climb` is one block of rungs, so paws and boots keep their rungs at any speed, up or down. Between moves it clings, and it digs, builds and lifts from a rung with one paw.
- **Waking:** `wake` plays once, and any order cuts it short. In the home trip the next command comes two ticks after waking, so only its start shows.
- **Tired:** below 0.3 energy the idle pose slumps. Neither recorded trip gets that low.

`captures/animations/` was taken in Ardia at twice the pixel density, then scaled to 1600 px wide. The home and workshop trips were paused in the lab viewer, and most clips were then held at a telling moment of their loop. `sleep-night.png` and `wake.png` come from the `day` replay. `sleep-day.png`, `wake.png`, `dig.png`, `build.png` and `pick-up.png` were taken again after the cutaway went, with the camera zoomed all the way in, inside the room; they are 1529 px wide.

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

## Final captures (22 December 2026)

`captures/final/` was taken in Ardia at `20be952`, with the new clips, at twice the pixel density, then scaled to 1600 px wide. The pictures of the inside, the doorway and the cottage were taken again after the cutaway went, 1529 px wide or as sheets of small tiles. The island pictures repeat the look-1 framings with the camera calls and replay times of look-2. The home and workshop trips were recordings of the committed command lists, deleted since. All lab pictures use the lab's inspection lighting. The three `home-trip-*.png` still show an empty "Population history" panel, which no longer appears for that trip.

**Against look-2:** in the eight outdoor framings of the `day` replay, 0.3% to 1.3% of the pixels differ by more than 10 levels in 255, as one-pixel smoothing along block edges. After a 2-pixel blur at most 0.01% still do, so no shape or colour changed. In the three home-trip framings only the creature's pose and the panel text differ. Against look-1, compared by eye, the only other changes outdoors are the approved trim and altar.

| Capture | What it shows |
| - | - |
| ![](captures/final/island.png) | The island at mid-morning. Unchanged. |
| ![](captures/final/home.png) | Home: cottage, garden, pond and yard. Unchanged. |
| ![](captures/final/cottage-day.png) | The cottage by day, with the grey trim. |
| ![](captures/final/find-it-indoors.png) | Looking for the sleeper by day, home trip, tick 30,000. From the door side at view heights 12, 7, 4.2 and 2.2 m: the house hides it until the camera is in the room. Then from behind at 4.2 m, and from behind at 2.2 m, looking down. |
| ![](captures/final/inside-asleep-night.png) | Asleep at night, `seek=5`, zoomed all the way in from the door side. |
| ![](captures/final/door-out.png) | Walking out, home trip, ticks 36,190, 36,199, 36,205 and 36,221: from the front, the side and inside. Taken again with the [door that opens](#the-door-and-the-steps-task-15h-22-december-2026). |
| ![](captures/final/door-in.png) | Walking in, home trip, ticks 129, 134, 139 and 158: from the front, the side and inside. |
| ![](captures/final/steps.png) | Down three terraces to the garden, `day` replay, 207.4 to 210 s. |
| ![](captures/final/watchtower.png) | The watchtower ruin. Unchanged. |
| ![](captures/final/ruin-wall.png) | The ruin wall the home trip salvages. Unchanged. |
| ![](captures/final/boulders-spine.png) | Boulders on the stone spine. Unchanged. |
| ![](captures/final/sea-stacks-arch.png) | Sea stacks and the arch. Unchanged. |
| ![](captures/final/altar-stone-circle.png) | The stepped altar. |
| ![](captures/final/home-trip-tower-ladders.png) | Home trip, tick 39,300: the ladder line up the tower, the creature on top. |
| ![](captures/final/home-trip-tower-top.png) | The same from the south. |
| ![](captures/final/home-trip-eave-ladder.png) | Home trip, tick 40,930: replacing the eave from the ladder, now with the `ladder_work` clip. |
| ![](captures/final/climbing-tower-ladders.png) | Home trip, tick 38,997: climbing the tower's ladders. |
| ![](captures/final/digging-eave-from-ladder.png) | Home trip, tick 40,905, with the clip held at the start of its loop: digging the eave from the ladder. The paw strikes the wall at chest height, while the tile is 2 to 2.5 m over its feet. |
| ![](captures/final/sitting-on-stool.png) | Workshop trip, tick 71,321: sitting on the stool at the workbench. |

## Jérôme's final answer

22 December 2026, on the viewer at `4fc8762`, asked whether anything else should change before the merge: "no thats great!"

## The door and the steps (Task 15h, 22 December 2026)

Two things the viewer still drew badly were left: the creature walked through a closed door, and every half-metre step moved it in one frame. Jérôme said yes to changing both. Only the viewer changed. Both are drawn from the positions the server already sends.

**The door** opens for any creature whose way leads through the doorway, or that stands in it, and closes once its body is out of the leaf's way. It swings away from the creature, or toward it where a block or an object leaves less room on the far side. Open, it folds back against the wall. At a right angle it would stand where the creature walks: in the home trip that is 12 cm from the hinge.

**The steps** are a slope. The body rises over the last quarter metre before the block and comes down over the first third of a metre past its edge. On stairs half a metre deep it climbs evenly. The walk also keeps its pace now: before, each step slowed it to about 0.4 m/s and then sped it up to 2.3 m/s.

Looked at frame by frame in Ardia, in the `day` replay and the home trip, from the front, the side and inside:

- The leaf touches no wall and no furniture, and the creature's trunk stays clear of it.
- In the column next to the hinge, an ear and a paw pass through the leaf's edge for a few frames. They pass through the door frame in the same place, because the creature is wider than half the doorway.
- At tick 40,513 of the home trip the creature turns in from along the wall. The door starts to open only then, twice as fast, and its hood and elbow are already against it.
- On the recorded walks the feet sink at most 11 cm into a step on the way up. On the way down they are never below the ground.
- Stepping on and off the ladder at the cottage (home trip, ticks 40,805 to 40,819 and 40,958 to 40,975) was looked at afterwards, at `903444c`. It looks right.
