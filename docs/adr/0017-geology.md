# ADR 0017 — W5 ground, finite deposits and renewable resources

Decision for [W5](../superpowers/specs/2026-12-14-world-5-geology-design.md), 2026-12-14.
Amends the schedules in [ADR 0016](0016-w4-review-corrections.md) and
[ADR 0015](0015-vegetation.md).

## Authority

The offline Go generator applies the manifest's geology rules once to
the opening block world. The exported cells and subsequent committed
edits are the mineral stock. Loading a save, copying a state or visiting
an area never generates another deposit. Surface finds use the existing
finite scenery overlay. Each named plant's resource is a projection of
its paid product stock and has a zero external rate.

A non-plant `resource_node` owns its quantity, capacity and hourly rate.
Its item type selects one manifest supply rule with a gather duration
and permission for external renewal. Only a positive rate on a renewable
supply adds stock. Unsorted ore, iron ore, coal, sulfur, salt and gemstone
are always finite. The same item may have distinct owners, for example a
log from a plant and driftwood from an external supply in World Lab.

## Time and publication

The runtime and World Lab use the same schedule. All phases are zero.
The periods below apply to the installed 100 ms step.

| System | Law | Period in ticks |
| --- | --- | --- |
| weather | 1 | 3,000 |
| rain | 2 | 5 |
| soil | 4 | 3,000 |
| liquids | 8 | 5 |
| vegetation | 2 | 3,000 |
| resources | 1 | 1 |
| actions | 4 | 1 |

At each tick, visit positive-rate nodes in ascending entity ID order.
Each accrues `rateMilli × stepMillis`, using whole thousandths of an
item per simulated hour. Reject finer rates. Every 3,600,000,000 units
credits one item. Discard any surplus on reaching capacity and accrue
nothing while full. A gather later in the tick can take newly credited
stock. An opening made by that gather starts accruing next tick. Neither
the wall clock nor the length of a simulated day affects renewal.

Each stock increase emits one `resource_changed` with the node as
subject, the actual increase and the resulting quantity. A gather from
a node debits its stock and credits inventory in one action. Entity-only
changes leave the terrain revision alone.

## Recovery

Protocol **7.0.0** changes gather targets and tightens resource rules.
Keep block format **2**. Checkpoint **14** records the material admitted
for each active dig and a required `resourceCarries` list, empty when
there are no renewable nodes. Copy and hash these private values with
the state. Restore against the original bundle and exact schedule.
Rebuild the ordered list from the saved entities and require one matching
ID and explicit carry per positive-rate owner. Each carry lies in
[0, 3,600,000,000) and must be zero for a full owner. Replay only
committed ticks. There is no offline catch-up.

Refuse incompatible saves before writing world history. Start with a
fresh store. There is no migration.

## Decided 15 December 2026 · Water beds, surface rules and renewal

Jérôme chose to keep the W5 shoreline. The generator leaves every liquid
cell and the whole bed beneath it intact. A column beside water is also
protected when its top has liquid as a cardinal neighbour at that level
or one block above. Under a higher bank the buried layers can meet water
sideways, as real strata do. On the W5 island 1,282 such cells changed,
mostly from stone to limestone or sandstone. Water keeps its bed and
level. The island tests compare materials and contact wetness down to
bedrock against the template before geology.

Each geology config now declares two lists of ground materials.
A top in `fixedSurfaces` protects its whole column. A depth-zero deposit
may replace a top only when it belongs to `outcropSurfaces` and matches
the region and deposit host rules. Both lists may be empty. The bundle
rejects unknown or non-ground names and any fixed material listed as
an outcrop surface, region surface or deposit host.

Any item obtainable by digging a ground material is finite, including
mud from saturated soil. The material table and soil profiles determine
this even in worlds without geology. A supply cannot renew such an item.
World Lab can still renew driftwood because its log comes from a building
material.

[ADR 0018](0018-pre-w6.md) records the protocol and action law changes.
