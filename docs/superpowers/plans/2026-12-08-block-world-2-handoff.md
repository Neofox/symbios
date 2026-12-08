# Plan 2 handoff: for the executor

Jérôme reviewed and approved [plan 2](2026-12-08-block-world-2-go-world.md) for execution by a new executor. This note is everything you need beyond the plan itself. Claude reviews the result the next day.

## Where

- **Worktree:** `/Users/3i-a1-2025-005/Developer/perso/genesis/.claude/worktrees/wave-0b-renderer`. Run every command from there, and never `cd` to the main checkout.
- **Branch:** `block-world/base`. Plan 1 is done; the plan 2 doc is commit `f78cce2`.
- **Never** merge, push, or touch `main`. Jérôme decides merges at plan 3's look gate.

## Read first, in this order

1. `AGENTS.md`. Its "Block world base" section suspends the ownership table for this work; every other rule holds.
2. The plan: Global Constraints, Decisions, Review Focus, then the task you are on.
3. The spec, `docs/superpowers/specs/2026-12-08-block-world-design.md`: the amendment, §1, §7, §9 and §11.
4. `docs/adr/0012-block-world.md`, which is normative for blocks, fingerprints and the download.
5. `contracts/README.md`, before Task 5.

## How to run it

- **Order.** Do Tasks 1 → 7 in order, one commit or more per task, using the plan's commit messages.
- **Test-first.** Follow each task's steps: write the failing test first, watch it fail, then implement.
- **Checks per task.**
  - Every task ends with `make test` green.
  - Tasks 2, 4, 6 and 7 also run `make smoke`.
  - Task 7 also runs `go test -race ./internal/api/`.
- **Ledger.** Keep one at `.superpowers/sdd/2026-12-08-block-world-2-go-world/progress.md`. The directory is git-ignored; create it.
  - The first line is `# SDD ledger — plan: docs/superpowers/plans/2026-12-08-block-world-2-go-world.md`.
  - Start with one `Ruling:` line per item in the plan's "Decisions this plan makes".
  - After each task, write `Task N: complete (commits <first7>..<last7>, tests: <command> → <result>)`.
  - Record every deviation from the plan as `Task N: Ruling: <what> — <why> — <cost if wrong>`.
- **Reviews.** If you can run reviewers, have each task reviewed against its section of the plan before the next one starts, then review the whole branch after Task 7. Don't use Fable models for subagents.
- **Stop after Task 7** and its whole-branch review. Do not write or start plan 3.

## When to stop and leave a note instead of continuing

- A Task 3 benchmark misses its bound by more than 2×. A smaller miss is a `Ruling:` line, and you continue.
- The island export would have to change: its world fingerprint must stay `3e5df26d335c01ad`, and `pnpm --filter @symbios/web run assets:check` must stay green.
- Any step that would push, merge, delete a branch, or call OpenAI for real.

## Facts already established (probe run while writing the plan)

- **The seed creature's feet cell** at (0.5, 1.0, 2.5) m is block (257, 18, 261). It is standable: the block below is material 16, path.
- **Reachability under the plan's rules**, with blocking props snapped:
  - about 161,000 cells are standable, and about 120,000 of them are connected to spawn;
  - every cell the old 1 m navigation could reach maps to a reachable block column;
  - the oak is reachable within 1 m of its footprint edge, at a centre distance of about 1.3 m;
  - the cabin porch columns (x 236–237, z 270–271) are reachable.
- **Blocking props off the doubled grid.** 1,006 of the 1,104 blocking static props sit off the doubled grid, so the snap rule in Global Constraints is required. Every blocking prop's and entity's base y is already on a block boundary.
- **Seed entity block positions:**

  | Entity | Block position |
  | - | - |
  | Oak | (244, 19, 240), footprint 4 × 4 blocks, anchor x 242, z 238 |
  | Cabin | anchor (232, 18, 272), footprint 8 × 10, rotation 2 |

- **Material indices:** 0 air, 1 bedrock, 2 water (the only fluid), 3–18 ground, 19–25 building. Plank is 19.

## Repo rules that bite

- **Tooling.**
  - Use pnpm (`pnpm --filter …`, `pnpm -r run …`). Never npm, npx, yarn, bun or aube.
  - Go is 1.27 with `encoding/json/v2`.
  - TypeScript must stay erasable: no enums, no parameter properties, and relative imports end in `.ts`.
  - Never hand-edit generated code: edit `contracts/v1`, then run `make gen`. `make check-gen` is part of `make test`.
- **Never commit:** `apps/web/.captures/` (untracked on purpose), `.env` or any key.
- **Never use a bare `git stash`.** Use a WIP commit instead.
- **Fixtures.** The stream fixtures (`contracts/v1/fixtures/streams/*.jsonl`) are hand-written. Task 5 updates every `protocolVersion` in them and in the other fixtures.
- **Postgres tests** skip without `SYMBIOS_TEST_DATABASE_URL`. Report them as skipped; this plan does not touch `internal/store`.
- **Voxel study** (`~/Documents/deepseek-harness/default-workspace/voxel-look-reference`):
  - nothing from its `source/`, `models/` or `reference/` folders enters the repo;
  - the reference game is never named in code, comments or commits.
- **Leave alone:** the Vite dev server on port 5173 and the Chrome tabs "Voxel Look Study (127.0.0.1:5180)" and "localhost:5180".

## What to leave for the review

- The ledger, with every `Ruling:` line.
- The commits.
- The benchmark numbers from Tasks 1, 3 and 7, in the ledger.
- A final note in the ledger listing:
  - anything skipped or failing, with the exact command and output;
  - the whole-branch review's findings and what you did with each.
