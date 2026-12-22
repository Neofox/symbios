# Block world plan 8 — Acceptance

**Date:** 23 December 2026 · **Status:** built and merged; two measurements
on the M2 host are open · **Spec:** [Acceptance](../specs/2026-12-08-block-world-design.md#acceptance)

Plan 8 adds nothing to the world. It proves the block world as a whole. Most
of the spec's list was proven while plans 1 to 6 were built, so this plan
looks for what no check covers, and closes that.

## The list

| The spec asks | Proven by |
| - | - |
| **Agreement:** after digs, builds and flowing water, every viewer chunk and water body equals the backend's, in CI against the real runtime | **New:** [`mirror-check.ts`](../../../apps/web/scripts/mirror-check.ts) in `make smoke`. Until now CI compared the runtime with itself, and only a script that opens Chrome checked the viewer |
| Two viewers at once, and a restart into a new epoch | **New:** the same check. Two viewers stay with the breach world through `kill -9` and the restart on its store |
| **Drift is caught:** a corrupted chunk is downloaded again, and only what differs is rebuilt | `sync.test.ts`, "drift and reload()" |
| **The mind digs and builds** with a mocked model, and so does the rule-based fallback | `dig-build.test.ts` and `rule-based.test.ts` in the mind, `TestMockedMindDigsAndBuilds` in the runtime, on one shared fixture |
| **Determinism,** restore, and every refusal reason | `TestDeterminismWithEdits`, `TestEditsRestoreContinuity`, `TestEveryReasonCodeIsReachable` |
| **Conservation** of materials and water; the island at rest on tick 1 | `TestMaterialsAreConserved`, `TestWaterConservationLedger`, `TestIslandExportIsAtRest` |
| **The look** by day, dusk and night, with a cottage and a waterfall | Plans 5 and 6, approved. Dusk and night change with [plan 7](../specs/2026-12-22-block-world-7-light-and-sky-design.md) |
| **Performance:** the water step under 2 ms a tick | 0.069 ms for the lake's spill on the M2 Pro ([gate 8](../evidence/2026-12-21-plan6/perf-branch.md)) |
| **Performance:** whole-island GPU time no worse than about 10 ms at double pixel density, and an edit on screen within two frames | Open. To be measured on the M2 host, which is not set up |

## The mirror check

Each viewer is the page without its picture: the same stream driver, block
sync, verified store and water labels, in Node. While the script runs, the
check downloads `/blocks` again and again and finds the store each viewer had
at that very moment. There it recomputes every chunk's fingerprint from the
cells the viewer holds, and compares every water body.

It fails when a viewer differs, when a viewer needed a full reload to keep
up, when a script command fails, or after two minutes.

On 23 December, `make smoke` on an Apple M2 Pro that was busy with the World
Lab suite:

| World | Agreements | Edits followed live | Downloads | Reloads |
| - | - | - | - | - |
| Dig and build | 12, 5 of them after edits | 6 and 6 | 1 each | 0 |
| Breach, with `kill -9` and a restart | 11, at 6 water states | 219 and 210 | 2 each, one an epoch | 0 |

**Negative control.** With one block of one chunk changed in the first viewer
before the comparison, the check exits 1 and names the viewer and the chunk.

## Left open

- The two measurements on the M2 host.
- Drawing itself is not covered: whether the meshes show what the mirror
  holds is checked by the unit tests, and by eye.
