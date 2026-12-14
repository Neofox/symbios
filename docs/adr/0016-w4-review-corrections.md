# ADR 0016 — W4 review corrections: soil law 4 and liquid law 8

Proposed for W4.1 on 2026-12-14, for review. Amends the schedules of
[ADR 0015](0015-vegetation.md) and [ADR 0012](0012-block-world.md). It
does not rewrite them.

## Context

A code review of W4.1 at `0bcb76d5` found three defects in the world
kernel. Each one was reproduced by a regression test that fails at that
commit:

1. **Covered soil loses its nutrients.** If a plank or stone block covers
   a soil bed, the bed is no longer a supporting surface and has no zone.
   `moveZone` then finds no receiving zone and books the bed's whole stock
   to `ExcavatedNutrients`. Uncovering the bed leaves it with none. A dirt
   cover keeps the stock. The
   [W3 spec](../superpowers/specs/2026-12-11-world-3-hydrology-design.md)
   says: "Keep nutrients at the site when support remains."
   Test: `TestW4CoveredSoilKeepsNutrients`.
2. **Shared root zones hide scarcity.** `nutrientSupply` checked the zone's
   opening sample. That sample is taken before any grant, so a stage between
   integer draws, with no free reserve, in a zone a neighbour had just
   emptied, still got supply 1000 and limit `none`.
   Test: `TestW41SharedZoneScarcity`.
3. **Merged pools counted released water twice.** Suppose a fall closes
   and its source and target merge in the same liquid step. The survivor
   counted the litres one body had sent the other as used outlet capacity.
   It also added them back to the supply it divides among its dry lips. The
   first dry lip could then take the whole excess. Ordinary stepping
   reproduces this when either body survives: the shares were 106/0 L and
   166/0 L where the correct shares are 53/53 and 83/83.
   Test: `TestClosedFallMergeSharesDryLips`.

## Decision

### Soil law 4: supply after every grant

Each soil interval apportions the zone's stock among its owners, as
before. Supply now uses the stock left after all of those grants
(`allocateRoots` → `nutrientSupply(st, reserve, left)`). It no longer
uses the opening sample. The remainder is computed only after every grant
in the zone is settled, so the ID order of the owners cannot affect it.
Grants, requests and their order are unchanged. The ID-reversal tests
still pass.

This clarifies the spec. It does not amend it. The
[W4.1 nutrient spec](../superpowers/specs/2026-12-13-world-4-1-nutrients.md)
says that between requests a stage "with neither accessible stock nor free
reserve has zero supply". It never names the opening sample. Stock that a
neighbour took in the same interval is not accessible.

### Liquid law 8: transfers inside a union are not outflow

Each fall share and dry pour of a liquid step now records the body it went
to, by ID. When two bodies merge, the survivor inherits the capacity both
used, minus what either sent the other in that step (`mergeSpill`). Body
IDs are resolved through the step's earlier merges. That water never left
the union and was never debited from it. A spring's own release still
counts against its inflow. Everything else in law 7 is unchanged:

- the per-lip cap;
- the shared step allowance;
- dividing the reconstructed supply;
- conservation.

### Pins

The schedule is weather 1, rain 2, **soil 4**, **liquids 8**,
vegetation 2, actions 3. Checkpoint format 12, protocol 6.0.0 and block
format 2 are unchanged. Neither change moved any pinned digest, golden
event stream or restart hash in the suite. No existing fixture has an idle
owner without reserve beside a neighbour that takes the zone's last unit.
No fixture closes a fall and pours dry in the same step. The island and
hydrology digests did not move. So the suite does not show whether the
liquid path is live on Genesis Island. The long island and basin runs must
be repeated before anyone relies on them.

## Consequences

- Start with empty storage. A format 12 save with soil law 3 or liquid law
  4 to 7 needs its original runtime and bundle. Startup refuses such a save
  before writing. There is no migration.
- On a crowded bed, an idle plant stops counting a neighbour's withdrawal
  as its own supply. Under scarcity it can report `nutrients` and lose
  condition sooner than under law 3.
- A merged union's dry lips divide only water that can actually leave. A
  pool that merges and then pours can hold more water for that step than
  under law 7.
- The three-year basin comparison results recorded under soil law 3 and
  liquid law 7 no longer describe the running laws.

## Alternatives

- **Reuse the litter hold for covered soil.** `plantLitter.Held` keeps
  mineralized nutrients under a cover until the face is accessible again.
  It cannot hold zone stock:
  - each record needs a species that accepts the bed, and a bed no
    species accepts, or an empty catalog, cannot store or restore one;
  - moving zone stock into the litter pool needs a soil-ledger debit that
    does not exist;
  - releasing it would book the stock as `ReturnedNutrients` although it
    was never litter.
- **Keep a zone for a covered bed.** This changes geometry, capacity,
  infiltration and evaporation for every covered surface, which goes well
  beyond restoring nutrients.
- **Use the opening sample minus the grants of earlier owners.** That
  depends on ID order. The full post-grant remainder does not.

## Open

- **Covered soil (defect 1) is not fixed.** Keeping the stock needs a new
  persisted record, for example the covered bed and its nutrients. A new
  persisted record means checkpoint format 13. The plank and stone rows of
  `TestW4CoveredSoilKeepsNutrients` are skipped until that decision. The
  dirt row passes. Until then, covering soil with a non-soil block keeps
  exporting its stock as excavation. The soil ledger still closes, because
  the loss is recorded.
- **A spring as the merging source is untested.** The new test covers a
  finite source and a finite target, with each one surviving. Consider a
  spring that falls into a pool and absorbs it in the same step. Its
  shared `total` drops by the internal transfer. Its `own` counter still
  includes that release, so its later dry pours stay limited by its
  inflow. This direction errs on the conservative side, and no test pins
  it.
- **Basin and island evidence.** Rerun the three-year `forest-basins`
  comparison on the five known seeds (20261207, 20261208, 20261211,
  20261219, 20261220) under these laws. Do not use unseen validation seeds.
  Keep the gate thresholds and `cmd/worldlab/vegetation_verify_*.go`
  unchanged.
