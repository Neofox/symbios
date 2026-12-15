# Pre-W6 · Close the W5 review, seed the crop ingredients

**Design · 15 December 2026** · Starting point `c2e5c7d` · [World-first roadmap](../plans/2026-12-10-world-first.md) · [W5 design](2026-12-14-world-5-geology-design.md) · [ADR 0017](../../adr/0017-geology.md)

**Execution update · 15 December 2026.** Jérôme authorized island layout edits as needed and requested [checkpoint 15](../plans/2026-12-15-checkpoint-15.md) in the same delivery. Measure the [pre-W6 revision](../plans/2026-12-15-pre-w6.md) on format 14 first, then verify the compact format on the same island. Merge the verified work into `main` and push to GitHub. This supersedes the original timing and local-only merge instructions below.

## Why

W5 is complete on local `main`. A review after the merge found no defect in the W5 change, but it found a few rough edges and some leftover hard-coding. It also found that the W6 gate cannot be met as written: chains 8–10, 12 and 13 in [§4 of the roadmap](../plans/2026-12-10-world-first.md#4-combination-and-crafting-chains) need flax, wheat, herb and mushroom, and none of them exists on the island. Jérôme wants one pass that clears this before W6 starts, so the W6 design begins from a clean engine and an island that already holds every raw ingredient.

The island's shape is not fixed. The W0 and W1 island was an example. A habitat that does not work may be fixed by editing the terrain rather than by bending the species.

## Goals

1. Close each W5 review finding listed under [Engine fixes](#engine-fixes).
2. Move the geology generator's remaining hard-coded material names into world data.
3. Record the shore ruling and the checkpoint decision.
4. Make the flaky PostgreSQL writer-lock test deterministic.
5. Put flax, wheat, herb and mushroom on the installed island as visible, harvestable wild patches from the first tick.
6. Refresh the W6 section of the roadmap so the W6 design starts from facts that are true today.

## Non-goals

- No checkpoint shrinking. Jérôme chose a compact checkpoint encoding (checkpoint 15) and will take it as a separate step later. This pass records that decision only. The step has its own [execution plan](../plans/2026-12-15-checkpoint-15.md).
- No new actions, stations, tools, recipes or crafting chains. `plant` and `eat` stay unimplemented. That is W6.
- No ecology law, threshold or calibration change. No change to existing species profiles. Vegetation law 2, soil law 4 and liquid law 8 stay.
- No mushroom decomposer law. Under the current law a mushroom is a shade-tolerant plant that needs some light. A litter-feeding fungus would be a new law, decided later if wanted.
- No change to `apps/mind` source. Its test expectations may follow the regenerated island observation, as they did in W5.
- The smaller review notes stay out: corner-touching veins of one type, the geology work cap omitting scan cost, the iron mosaic's 34 quads per face, the TypeScript side not rechecking the generator's untouched fields, and `gatherable` promising only a one-unit gather.

## Anti-goals

- The W6 gate quietly depending on luck: a crop that only sometimes appears or fruits on a fresh island.
- A harvestable herb or mushroom that a human watching the viewer cannot tell apart from cosmetic decoration.
- A sight rule that tells a creature anything about a cell it cannot see, through a refusal code or otherwise.
- Changing W4 ecology criteria or closing the W4 gate as a side effect.

## Constraints

- Every [AGENTS.md](../../../AGENTS.md) rule holds: pure deterministic Go world, `world.Rand` only, ascending IDs, checked integer arithmetic, generated contracts both ways, no live model calls, pnpm.
- One executor, as for the world-first phases. Contract changes are made in place under [ADR 0012](../../adr/0012-block-world.md).
- [Current-only development](../plans/2026-12-14-world-5-geology.md#current-development-build): no save migration, no backward compatibility. The integrated change is versioned once against `main`, and a fresh store is required afterwards.
- Dedicated worktree `pre-w6`. Merge the verified branch into local `main`. No pull request.

## Approaches

Jérôme picked one option in each of three decisions.

| Decision | Options | Picked |
| --- | --- | --- |
| Where the new plants live | **A** Reuse the existing island sites: crops in the open fields, herb in a meadow, mushroom at forest edges chosen by a shade rule. **B** Author new habitats in the terrain source. | **A**, with permission to edit the terrain where a habitat does not work. B would cost more terrain, geology and viewer churn for the same ingredients. |
| Checkpoint size | **A** Compress in the stores; no format change. **B** Compact binary encoding; new format, checkpoint 15. | **B**, but later, by Jérôme. Only the decision is recorded in this pass. |
| How the work lands | **A** One branch, ordered tasks, one version bump. **B** Two branches: engine hygiene, then content. | **A**. One bump and one fresh store. The pinned fixtures churn once. |

## Engine fixes

Each fix starts with a test that fails on current `main`.

**No-renew rule from data.** [`compileSupplies`](../../../internal/world/resources.go) forbids renewal for six hard-coded mineral items, so a manifest can declare a renewable `block.gravel` or `block.stone` supply. That would be an endless source of a deposit material. Replace the list with a rule derived from the material table: no supply may renew an item that digging any `ground`-category material yields. This covers every soil, rock and mineral item, keeps World Lab's driftwood (`block.log` comes from a `building` material) and needs no geology section. Record the rule in ADR 0017.

**One distance rounding everywhere.** [`boxInReach`](../../../internal/world/scenery.go) sums three squares in one expression, which arm64 fuses into FMADD. Gather and clear reach can therefore differ between architectures at the exact boundary. [`271d583`](../plans/2026-12-14-world-5-geology.md#whole-branch-review) fixed the same problem for blocks through `dist2`. Round each square separately, as `dist2` does. Audit every float expression that feeds an action or observation decision for the same pattern. Today `blockCentreOf` and `eyePosition` fuse but are exact because blocks are 0.5 m on a whole-metre origin. Make them non-fused too, so the guarantee no longer depends on block size.

**Building needs sight.** [`checkBuild`](../../../internal/world/edit.go) has no sight check. Inside reach, a build into an unseen air cell is accepted and a build into an unseen solid is refused with `cell_not_empty`, so refusal codes map hidden cavities. Require the target cell to be visible through the existing [sight rays](../../../internal/world/sight.go), traced to the centre of an open cell. Check reach first, then sight, then everything else. Refuse every hidden target with `unknown_target`, whatever it holds, as hidden digs already are. Recheck at admission, start and completion, as dig does. Put the check in one helper that W6 `place` will reuse. The `dig-and-build` and `breach` examples must still pass through legal actions, with adjusted commands if needed and the changes noted in the ledger.

**Strict restored gather timing.** A restored gather cursor is checked only against the action's maximum duration, while a dig cursor must match its pinned material exactly. Make a restored gather's remaining duration agree with the durations the bundle can actually produce for that target and item. Do it without changing the checkpoint's shape, which stays at version 14. A target that died or was cleared before the checkpoint is a legitimate stale target and must not be reported as corrupt. The builder chooses how close the check can get within those limits.

**Prospect sighting cannot be skipped.** In [`prospect.go`](../../../cmd/worldlab/prospect.go) the pre-command check runs only when `s.Tick+1 == entry.SubmitTick` for the command at the cursor. If the previous command ends exactly one tick before the next submit, the check is silently skipped. Track a per-command flag and fail the run when a dig or entity gather reaches its submit tick without its check having run. Drop the comparison `obs.Tick != cmd.ObservedTick`, which can never be true.

## Geology names in data

The generator still names materials in Go: [`bareGround`](../../../internal/world/veins.go) lists which tops may become outcrops, and [`geology.go`](../../../internal/world/geology.go) skips columns topped by `path`, `tilled_soil` or `pond_bed`. `validateGeology` accepts these as ordinary surfaces, then the generator ignores them without saying so. Move both lists into the `GeologyConfig` contract as required fields: which top materials are never altered, and which top materials may be replaced by an outcrop. Validate them against the material table and against each region's surfaces. Fail at load when a region lists a never-altered material as a surface. The installed island must regenerate **byte-identical** at this step, before any species work changes it, which proves the move changed nothing.

## Shore ruling

The generator protects a column only when its top lies within one block of adjacent water. Under higher banks it rewrote 1,282 buried cells that touch water sideways, mostly stone to limestone and sandstone, which are wettable. Lake and pond floors stay untouched. **Jérôme ruled on 15 December 2026 to keep this.** Record it in ADR 0017 with the reason: water keeps its bed and level, and a bank's buried layers may meet the water as real strata would. Add an island-level test: every cell beneath a liquid column and every liquid cell matches the pre-geology template.

## Flaky writer-lock test

`TestLostWriterSessionCannotCommit` closes the writer's connection and immediately takes the lock again. PostgreSQL releases a session's advisory lock only when that server process exits, which happens asynchronously. Under load the replacement sometimes finds the lock still held. Before reacquiring, the test must wait until the old server process is gone: record its PID before closing, then poll `pg_stat_activity` with a bounded deadline. Production behaviour is unchanged. A runtime restarted while the old session is still closing fails fast, as designed.

## Wild crops on the island

[World Lab's manifest](../../../worlds/fieldlab/manifest.json) already defines `flora.wheat`, `flora.flax`, `flora.herb` and `flora.mushroom`, with their scenery kinds and catalog assets, and the World Lab `products` case exercises them. Port them to the island and append them after the nine existing species, so indices that tests rely on keep their meaning.

| Species | Raw W6 ingredient and how it is obtained | Where it starts |
| --- | --- | --- |
| Flax | `seed.flax` by gather in fruiting; `material.flax_fibre` by clear in mature or fruiting | Patches in the open `fields` site |
| Wheat | `seed.wheat` by gather in fruiting; `material.wheat` (the grain) by clear in mature or fruiting | Patches in the open `fields` site |
| Herb | `material.herb` by gather in fruiting | Meadow clumps, away from the fields |
| Mushroom | `material.mushroom` by gather in fruiting | Forest-edge clusters on cells shaded by exactly one mature crown |

- **Scenery props, not named entities.** Clear yields only reach `scn_` owners, so every patch is a set of scenery props with an opening stock. Append them after the `forest()` output in [`island.terrain.ts`](../../../assets/source/terrain/island.terrain.ts) so existing `scn_` IDs keep their numbers.
- **Soils.** Use the island's soil list. The World Lab profiles include `compost`, which the island has neither as a material nor as a soil profile.
- **Mushroom light.** The species needs light between 30 and 500 permille. Open sun is too bright and two overlapping crowns are too dark. The mushroom glade is open sky. Choose placement cells by computing canopy shade at opening, and check them in the lab across a year. If no stable margin exists, adjust the terrain or the trees around a chosen spot. Do not change the species' light band.
- **Telling crops from decoration.** On the island, `deco.flower_white` and `deco.mushroom` are also scattered as cosmetic decoration. A harvestable herb or mushroom must be visibly distinct from that scatter, either through its own assets or by removing those two decoration types from the scatter.
- **Reliability is the gate.** On a fresh installed island (seed 20261207), a single frozen-command World Lab walk from spawn must obtain all six items in the table through legal actions within the first simulated season: `seed.flax`, `material.flax_fibre`, `seed.wheat`, `material.wheat`, `material.herb` and `material.mushroom`. One harvest window at opening is enough; staggered or season-long supply is not required. The fruiting window of these annuals lasts about two island days, so patches open in fruiting with stock. Long-term persistence is reported, not gated: run the island without a creature for three years, then record each new species' population and whether it is still alive. Annuals and the open W4 ecology gate may make that a failure. Report it as one.
- **Geology knock-on.** New footprints are protected cells, so vein placement may shift. If it does, re-derive the W5 prospect walk and re-record its hashes. Earlier W5 evidence stays as history at its commit.

## Roadmap and decisions

- **W6 section of the world-first plan:**
  - Replace the 3.2.0/4.0.0 contract note with the current-only rule.
  - Point chain 6 at `block.iron_ore` and note coal as an available fuel.
  - Name the four new island species and `material.wheat` as the grain.
  - List what this pass hands W6: the sight helper for `place` and the data-derived no-renew rule.
  - Carry the undemonstrated W5 option "seasonal access, a clay bank under water", erosion and lava as deferred.
- **§1.2 follow-ups:** record the checkpoint decision with the measured breakdown.
  - 8.8 MB at opening and 11–12 MB in steady state, written every 10 ticks.
  - The soil field records dominate; 60–76% of the bytes are repeated field names.
  - Gzip would shrink it about 30 to 40 times.
  - The chosen fix is a compact encoding as checkpoint 15, a later step taken by Jérôme.
- **Wiki and contracts README:** refresh the roadmap and versions pages when the branch lands.

## Versions

The integrated change bumps once against `main`:

- **Protocol 8.0.0.** `GeologyConfig` gains required fields.
- **Actions law 5.** Build sight and reach rounding change outcomes.
- **A new bundle and opening fingerprint.** New species, props and perhaps veins.

Checkpoint 14, block format 2, resources law 1, vegetation law 2, soil law 4 and liquid law 8 are unchanged. Every operator store must start fresh.

## Verification

- Every fix has a test that fails on `c2e5c7d` and passes afterwards.
- The island regenerates byte-identical after the geology-names change, before any content change.
- After the species work, two clean builds match the committed export, and Go and TypeScript agree on the fingerprint.
- All pinned fingerprints, plant counts, the island observation and the stream fixtures are updated through their documented producers, never by hand.
- The ingredient run and the three-year persistence run are recorded with commands and digests.
- `make ci` with PostgreSQL required, `make db-test`, `make race`, asset checks and the wiki build pass. Run the writer-lock test 50 times under `make test`'s parallel load.
- One reviewer per risky task (build sight, gather restore, crop placement) and a final whole-branch review. Reviewers do not use Fable.

## Calls made for Jérôme

The reviewer left four questions open. Jérôme asked for them to be settled without another round, so these are Claude's calls. He can overturn any of them.

1. **One harvest window is enough.** The gate needs all six ingredient items, seeds included, once, from one frozen-command walk in the first season (see [Wild crops](#wild-crops-on-the-island)). Staggered fruiting would depend on weather luck, and it may be impossible without changing the species.
2. **Installed seed only.** The ingredient gate and the three-year persistence run use the installed weather seed, 20261207. A fresh live island is exactly that world. Other climates are W4 calibration work.
3. **The W4 forest check is information only.** Run `vegetation -case forest-island` on the new island and record its verdict next to the verdict from `c2e5c7d`. W4 stays open whatever it says. The case and the criteria stay unchanged. New crop props may move its regions; record that as a finding.
4. **Mind tests may follow the fixture.** As in W5, the Mind's test expectations may be updated to match the regenerated island observation. No Mind provider or source code changes.

## Left to the builder

- Patch sizes and counts.
- Each new prop's opening stage and stock, within the gate.
- Exact placement inside the sites.
- How herb and mushroom are made distinct.
- The new `GeologyConfig` field names.
- How close the gather restore check can get without a checkpoint change.
- Any terrain edits a habitat needs.
- Task order, as long as the geology-names change lands before the content.
