# ADR 0021 — Post-W6 corrections: actions law 7, vegetation law 3 and checkpoint 17

Accepted 16 December 2026. Amends the [W6 schedule and format](0020-workshop.md).
[Implementation and checks](../superpowers/plans/2026-12-16-post-w6-fixes.md#ledger)

## Context

The post-W6 review found one behaviour bug, several ways for refusals
to reveal hidden state, restore gaps and audit gaps:

- An omitted gather product resolved to the first stocked item. With
  a tool-gated product, `precondition_failed` revealed what an unknown
  item would have hidden.
- `place` checked the cells it filled, but not the support under them.
- A cleared prop returned `already_cleared` even out of view.
- A full pack dropped known recipes from the observation. The craft
  refusal then differed by knowledge: `inventory_full` for a known
  recipe, `unknown_target` for an unknown one.

The format 16 island checkpoint was 317 KB stored and 1.23 MB raw at
tick 51,000. Over three simulated days it peaked at 565 KB.

## Decision

**Actions law 7.** At admission, start and completion:

- **Gather.** An omitted product resolves to the one gather yield the
  actor can take with its carried tools. A product behind a missing tool
  refuses `not_gatherable`, the same as an unknown product. Two
  candidates refuse `invalid_params`. A restored omitted selection may
  only have left out yields behind a required tool.
- **Place.** After the box is known to be empty, the creature must see
  the top face of every support cell under the object, or the action
  refuses `unknown_target`.
- **Clear and gather.** Sight comes first, then reach, then the target's
  kind. An unseen pivot refuses `unknown_target`, including a cleared prop,
  a rock and an entity that cannot be gathered.
- **Personal actions.** Eat, drink, rest and sleep accept only the target
  kinds their definition declares. An `entity` rest or sleep needs a
  target. A `none` rest or sleep refuses one.
- **Craft.** A known recipe stays listed when only the pack is full.
  Craft stays unavailable in that case, and a submitted craft refuses
  `inventory_full`.
- **Held load IDs.** No command may reuse the ID that a waiting batch
  holds as its load, or restore would find that command in place of the
  load. It refuses `invalid_params`. Command IDs are one namespace, as
  the command book's duplicate check already shows.

**Bundle check.** A heated recipe's process time equals half its fuel
points times 60,000 ms. All twelve installed heated recipes comply.

**Vegetation law 3.** A sown seed is credited for germination only from
its release tick. Natural seed lots are unaffected.

**Restore.** A running or ready batch must still have its load record
while that record lies within command retention. Past retention, the
record may be gone. The file store refuses a checkpoint of another
format before it repairs the journal.

**Checkpoint 17.** The fields section codes every cell list as signed
deltas of the volume index. Bed films are coded together as columns: index
deltas, routing flags and remainders as runs, and films as deltas. A CRC-64
digest of patch keys, terrain sizes and zone beds binds the saved directory
to the directory rebuilt from the restored volume. Column deltas wrap, so
every pair of `int64` values round-trips. The writer refuses a cell outside
the volume. Flate stays at best speed. State hashes do not change.

Protocol 9.0.0, block format 2 and workshop law 1 are unchanged. The
schedule is weather 1 (3,000 ticks), rain 2 (5), soil 4 (3,000), liquids 8
(5), vegetation 3 (3,000), resources 1 (1), workshop 1 (1) and actions 7 (1).
**Start a fresh store.** There is no migration.

## Consequences

| Island checkpoint | Format 16 stored / raw | Format 17 stored / raw |
| - | - | - |
| Tick 51,000 | 316,952 / 1,225,894 B | 129,717 / 925,435 B |
| Tick 2,079,000 | 564,722 / 1,684,766 B | 215,962 / 1,132,100 B |
| Tick 2,517,000 | 426,108 / 1,404,594 B | 229,335 / 1,093,462 B |

The state hashes at all three ticks are identical across both formats.
[`TestCheckpoint17Island`](../../internal/world/checkpoint_test.go) holds
tick 51,000 under 1 MB raw and 150 KB stored. Vegetation keeps growing
over three days, so later checkpoints exceed 150 KB stored. On the
development Mac, marshalling takes about 9 ms at tick 51,000 and 11 ms at
day three: fields encoding about 5 ms, flate about 3.5 ms.

The workshop trip audit now also requires:

- by day, the charcoal-glass window alone setting the work light, with
  no brighter torch or pane (chain 5);
- rain arriving on the roof while it rains on the roof's region, over a
  bed that receives none (chain 7);
- four kiln-fired bricks traced into the brick wall (chain 2);
- night work by torchlight (chain 12).

Travel and inspection no longer count as overlapping work.

## Alternatives

- **Higher flate level.** Level 6 saves 15% at day three for 2.5 ms more
  per save. The structural coding had already removed most redundancy.
- **Per-column coding choice** (delta, plain or runs) would save about
  12% of the fields section. The remaining bytes are mostly real state:
  ground water, zone water and heat remainders.
- **Binary coding for the JSON sections.** These total under 40 KB raw.

## Open

- `move_to` toward a position can learn of a hidden obstacle through
  `path_not_found`. Planning is omniscient over terrain, as it was before
  W6. The creature's spatial model belongs to the mind phase.
