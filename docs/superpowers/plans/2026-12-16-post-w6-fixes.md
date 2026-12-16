# Post-W6 corrections

**Status · 16 December 2026 · done.** Claude implemented this pass directly
from the post-W6 review, at Jérôme's request. It follows
[W6](2026-12-15-world-6-crafting.md). [ADR 0021](../../adr/0021-post-w6-corrections.md)
records the decisions. Protocol 9.0.0 and block format 2 are unchanged.
Actions law 7, vegetation law 3 and checkpoint 17 need a fresh store.

## Scope

The post-W6 review of `38797f5` ran CI and five independent reviewers. Jérôme
asked for every finding to be fixed, minors included, and for a better
checkpoint size than the checkpoint 15 target.

| # | Finding | Fix |
| - | - | - |
| 1 | An omitted gather product took the first stocked item. A tool-gated product refused `precondition_failed`, unlike an unknown one. | Resolve the product at admission among the yields the carried tools allow; refuse `not_gatherable` alike. |
| 2 | `place` did not check sight of the support. | Ray to the top face of each support cell after the emptiness check. |
| 3 | A file store repaired a journal before refusing another format. | Check the format first. |
| 4 | A running batch could restore without its load command and yield free outputs. | Require the load record while it lies within retention. |
| 5 | A full pack hid known recipes, so the craft refusal depended on knowledge. | Keep known recipes listed. Craft stays unavailable and refuses `inventory_full`. |
| 6 | A sown seed was credited for the whole soil interval. | Credit from its release tick (vegetation law 3). |
| 7 | Personal actions ignored their definitions' target kinds. | Admit only the declared kinds. |
| 8 | A station load could reuse a waiting batch's command ID. | Refuse any command with that ID, `invalid_params`. |
| 9 | Heated recipes could take more or less time than their fuel. | Bundle check: process time = fuel points ÷ 2 × 60,000 ms. |
| 10 | A cleared prop revealed `already_cleared` out of view, and reach came before sight. | Sight, then reach, then kind; an unseen pivot refuses `unknown_target`. |
| 11 | Section reads kept spare capacity. | Read in doubling chunks, capped at the section size. |
| 12 | The trip audit did not measure chain 5's indoor light or chain 7's rain shelter, and counted travel as overlapping work. | Measure both. Trace fired bricks into the wall. Count only work. |
| 13 | Checkpoints grew to 565 KB stored by day three. | Checkpoint 17 columns and a geometry digest. |

**Not changed, with reasons.**

- `move_to` toward a position can learn of a hidden obstacle through
  `path_not_found`. Terrain planning was already omniscient before W6. It
  waits for the creature's spatial model in the mind phase.
- The envelope checks the version before the CRC, so a genuine old save is
  refused by its version, not as corrupt.
- `ReadyPickup.loadCommandId` is needed to collect a batch.
- Placed-object and station caps are deliberate bundle limits.
- `smokecheck` follows the fixed smoke script by design.
- A placeable item with no further recipe is not a dead end: building it is
  its use.
- The trip's `chains.csv` is copied from `worldlab workshop` output.
  `verify-workshop` checks it with the other run files against the
  run's `SHA256SUMS`.

## Ledger

All commands ran through `rtk proxy` with Go 1.27.4, pnpm 12.27.0 and Node
26.14.0 on darwin/arm64. The PostgreSQL runs used a scratch database on
PostgreSQL 18.7 with `SYMBIOS_TEST_DATABASE_REQUIRED=1`.

1. **Gather, place, restore, craft, seeds, personal actions, heat, scenery
   and section reads** (`6bf5f40` to `d023020`). Each fix has a regression
   test. Two of the fixes, the gather product behind a tool and
   the hidden cleared prop, were also checked against the recorded trip
   (`worldlab workshop`, `verify-workshop`) and the crops walk before the
   law bump.
2. **Trip audit** (`6cfec48`). Chains 2, 5, 7 and 12 now need measured
   facts. `TestWorkshopMeasuredChains` fails each chain without its fact.
3. **Checkpoint 17 and law bumps** (`3464a69`, `ea690c6`). A size scan every
   3,000 ticks over three simulated days found the peak. `main`'s format 16
   and this branch gave the same state hashes at ticks 51,000, 2,079,000
   and 2,517,000, sized as in [ADR 0021](../../adr/0021-post-w6-corrections.md#consequences).
   `TestCheckpoint17Island` now also pins tick 51,000. `TestRecordColumnsWrap`
   and `TestCellColumnBounds` cover the new coding. The writer refuses a
   cell outside the volume, so three corruption tests now expect that
   refusal on write.
4. **Whole-branch review** (opus). It found no codec, determinism or
   admission disagreement. Its five findings are fixed in `f6684a7`:
   - sight before the kind of a hidden rock or non-gatherable entity;
   - the held load ID guarded for every command;
   - entity-only rest and sleep;
   - the indoor-daylight fact, which held trivially, now ties the work
     light to the charcoal-glass window;
   - the roof fact, which was static geometry, now needs rain arriving
     on the roof.

**Results.**

- `go run ./cmd/worldlab workshop -seed 20261207 -commands docs/superpowers/evidence/2026-12-15-w6/commands.jsonl -out <dir>`
  recorded 297 commands, run digest
  `106899435f560d9a5f2e83176d4b8a596d3835a7b037995b98eb42d357b5da5e`
  (the schedule carries the new law versions).
- `go run ./cmd/worldlab verify-workshop -out <dir>` verified all fourteen
  chains with the stricter facts: cursor 11,843 and closing hash
  `02c52f3bde4142a48589575af85faca3d17af96701ba0f36d94741d6a37f280b`,
  unchanged from W6.
- `go run ./cmd/worldlab geology -case crops -seed 20261207` reproduced the
  [recorded walk](../evidence/2026-12-15-pre-w6/walk.md): events `95709c94…`,
  end hash `01c2b6fb…`, resume at tick 610.
- On `f6684a7`, after the review fixes:
  - `make db-test` passed: `internal/store`, `filelog`, `internal/runtime`
    and `cmd/runtime`, none skipped.
  - `make test` passed with PostgreSQL required, including the TypeScript
    suites: 531 contract, 63 Mind and 596 web tests.
  - `make race`, `make smoke` and `sh docs/wiki/run.sh build` passed.
