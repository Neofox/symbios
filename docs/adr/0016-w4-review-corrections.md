# ADR 0016 — W4 review corrections: checkpoint 13, soil law 4 and liquid law 8

Accepted for W4.1 on 2026-12-14 after two independent reviews. Amends the schedules of
[ADR 0015](0015-vegetation.md) and [ADR 0012](0012-block-world.md). It
does not rewrite them.

## Context

A code review of W4.1 at `0bcb76d5` found three defects in the world
kernel. Each one was reproduced by a regression test that fails at that
commit:

1. **Covered soil lost its nutrients.** If a plank or stone block covers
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

### Checkpoint format 13: covered soil keeps its stock

The field record has a new list, `buried`. Each entry holds a soil bed's
nutrients while another solid covers it. The list is in bed order, one
entry per bed. Edits move stock as follows:

- **A cover removes a whole zone.** Each removed bed's equal share
  (`bedShare`) is handled in this order:
  - if the bed's own soil is still in place and only soil lies between it
    and the new top of its column (dirt placed directly on it), the share
    goes to the zone at that top, as before;
  - otherwise, if the bed's own soil is still in place under a solid, the
    share stays at the bed as a `buried` entry, even when soil tops a
    plank or stone cover, and whether that soil came first, last or in
    the same edit;
  - a bed whose own soil the edit removed gives its share to the zone now
    supporting its column, or exports it as `ExcavatedNutrients` when there
    is none, also as before.
- **A cover removes only part of a zone.** The rest of the zone keeps the
  whole stock, as before. If the last bed is covered later, its entry holds
  the stock of the whole former zone. Where the stock ends up therefore
  depends on the order of the covers.
- **Uncovering.** When a bed with an entry becomes a zone bed again, its
  zone takes the stock back, in zone and bed order, and the entry is
  removed.
- **The covered soil itself is removed or replaced.** The soil now
  supporting that column receives the stock. If there is none, the stock
  is exported as `ExcavatedNutrients`, as for an exposed bed that is dug
  out.
- **A deeper cover.** Another block on the cover, including dirt, leaves
  the entry where it is. A newly placed soil block never inherits it.

Held stock counts in `AvailableNutrients`. The soil identity and the
vegetation budget therefore close with no new counter, and no
`Excavated` or `Returned` booking is made for it. Litter that a cover holds
keeps its own path: its mineralized units go to the zone at the first decay
after the bed is uncovered.

Restore refuses an entry that:

- is out of order or duplicated;
- holds zero units or more than the remaining stock room;
- does not sit on root-zone soil under another solid.

The public format 2 fingerprint does not cover fields. The private state
hash does, so every state hash changes with format 13.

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
counts against its inflow. So when a spring falls into a pool and absorbs
it in the same step, the union's used capacity can drop below the spring's
own release, while its dry pours stay bounded by supply minus that
release. This errs on the conservative side.
`TestMergeSpillKeepsSpringOwnRelease` and the spring row of
`TestClosedFallMergeSharesDryLips` pin it. Everything else in law 7 is
unchanged:

- the per-lip cap;
- the shared step allowance;
- dividing the reconstructed supply;
- conservation.

### Pins

The schedule is weather 1, rain 2, **soil 4**, **liquids 8**,
vegetation 2, actions 3. The checkpoint format is **13**. Protocol 6.0.0
and block format 2 are unchanged.

None of the three changes moved a pinned digest, golden event stream,
block fingerprint or restart check in the suite. Unpinned private state
hashes change with format 13. So does the World Lab input identity,
because it includes the checkpoint format. No existing fixture has an idle
owner without reserve beside a neighbour that takes the zone's last unit.

The liquid law 8 merge path is live on Genesis Island. A probe of
`mergeSpill` found merges whose two sides sent each other water in the same
step:

- On the island, the lake absorbs the pool its breach formed after sending
  it 200 L. This happens in `TestBreachScriptCompletes`,
  `TestBreachRestartMidDrain`, `TestBreachCheckpointMidDrain`,
  `TestBreachOpensAWaterfall` and `TestWaterIsConserved`. One of the
  `internal/world` runs also merges a river with a pool it sent 625 L.
- In World Lab, `TestW4Cases*` and `TestW3LayoutsBasinSources` merge two
  basins with pools they each sent 5 L.

Law 8 lowers the survivor's used capacity in each of those steps. Used
capacity is read only when a body pours at a dry lip. In none of those
steps does the survivor pour at a dry lip after the merge, so no island,
hydrology or World Lab digest moved. Only the new fixtures reach that
case. The long island and basin runs must be repeated before anyone relies
on them.

## Consequences

- A fresh store is required. There is no migration.
- Covering soil with plank, stone or any other non-soil block no longer
  exports its stock.
- On a crowded bed, an idle plant stops counting a neighbour's withdrawal
  as its own supply. Under scarcity it can report `nutrients` and lose
  condition sooner than under law 3.
- A merged union's dry lips divide only water that can actually leave. A
  pool that merges and then pours can hold more water for that step than
  under law 7.
- The three-year basin comparison results recorded under soil law 3 and
  liquid law 7 no longer describe the running laws.

## Alternatives

- **Reuse the litter hold for covered soil** instead of a new record. `plantLitter.Held` keeps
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

- **Basin and island evidence.** Rerun the three-year `forest-basins`
  comparison on the five known seeds (20261207, 20261208, 20261211,
  20261219, 20261220) under these laws. Do not use unseen validation seeds.
  Keep the gate thresholds and `cmd/worldlab/vegetation_verify_*.go`
  unchanged.
