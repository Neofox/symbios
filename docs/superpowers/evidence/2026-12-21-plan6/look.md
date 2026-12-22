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
3. **The boulders are small.** The cover rule left out 56 cells across 12 stamps. One boulder keeps 1 of its 6 cells and six lose about half. On the stone spine they read as one- or two-block lumps.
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
