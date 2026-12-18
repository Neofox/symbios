# Island water laws: calibration · 18 December 2026

Task 3c of the [island redesign plan](../../plans/2026-12-17-island-redesign.md)
tunes baseflow (soil law 6) and transpiration (vegetation law 5) on the
island and on `seasonlab`. This note starts with what Task 3a measured
before any tuning.

## Seepage faces at the opening (Task 3a)

A scratch test, deleted before the Task 3a commit, read the installed
island's opening state at soil law 6 with `baseflowRate` 4. These are its
figures.

**Who can receive.** 516 of the 15,772 ground patches have at least one
seepage face: 2,142 faces in all.
- Pools: 288 patches, 1,086 faces.
- The sea: 236 patches, 1,056 faces. Eight patches touch both.

**What the receiving water stands on.** At every seepage face, the water
stands on a soil bed with a root zone.
- Pools stand on `pond_bed`: 672 faces at 125 mm deep, 414 at 625 mm.
- The sea stands on `sand` (972 faces) or `marsh` (84), 875 mm deep.

So 672 pool contacts are as shallow as a rain sheet at the minimum
depth. Depth and floor cannot tell a shallow channel from a sheet on the
step below a riser. Only the body's origin can. That is why formed bodies
(`wb_f…`) receive no baseflow (ruling below).

**Banks above the waterline get nothing.** Scanning down beside each
permeable bed finds water at 3,898 faces. 2,142 of them are the seepage
faces above. The other 1,756 look over a channel or the sea 1 to 12
layers below, with air beside the bed at its own layer. By the spec's
definition these are not seepage faces. Their patches drain only through
the existing seep and the lateral exchange.

**Heads start below the channels.** At the opening, the head lies above
the receiving level for only 10 of the patch-body pairs. In 250 mm bins
from −1,000 mm, the head-minus-level histogram is
`[214 187 102 27 7 1 2 0 0 0 0 0]`. Baseflow therefore starts only as the
water table rises in the wet seasons.

**Open question for Task 3c.** Whether 516 receiving patches can drain the
island is not settled by reading. The first island probe on 20261208
should compare groundwater-to-body plus groundwater-to-sea with candidate
1's seepage onto land, about 3,800 m³ a year.

## Rulings in Task 3a (Claude's call)

- **Formed bodies receive no baseflow.** A body the liquid step formed
  (`wb_f…`: a pour of film from rain on land, or a split part) takes no
  baseflow. This keeps the spec's "baseflow must never feed a flood" for
  a sheet on the step below a riser, which touches the riser's beds
  exactly as a 125 mm channel touches its bank. The merge rule already
  ranks authored bodies above formed ones (W5), so an authored stream
  keeps its ID and its baseflow when it absorbs a formed part.
  `TestBaseflowSkipsFormedAndFrozenPools`.
- **Frozen pools receive no baseflow.** Their waterline is ice. Same
  test.
- **A sea lying on a bed receives nothing,** as a sheet does. Law 5's
  coastal release checked all six faces of a bed. Law 6 checks side faces
  only, with the level below the bed's top. `TestW3GroundwaterStackedBeds`
  ("sea over upper bed") and `TestBaseflowToTheSea`.
