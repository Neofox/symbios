# ADR 0025 — A home of blocks, ladders and picking up

Proposed on 22 December 2026, awaiting Jérôme. It becomes accepted when he
approves the look, the gates and the merge. It replaces the installed
island of [ADR 0023](0023-island-redesign.md) and amends:

- the scenery numbering of [ADR 0012](0012-block-world.md);
- the solid cabin of [ADR 0011](0011-shared-island-terrain.md);
- the trap screen behind the island gate of [ADR 0023](0023-island-redesign.md).

[Design](../superpowers/specs/2026-12-21-block-world-6-buildings-design.md) ·
[Plan](../superpowers/plans/2026-12-21-block-world-6-buildings.md) ·
[Gate](../superpowers/evidence/2026-12-21-plan6/gate.md) ·
[Home trip](../superpowers/evidence/2026-12-21-plan6/home.md) ·
[Look](../superpowers/evidence/2026-12-21-plan6/look.md) ·
[Review record](../reviews/2026-12-21-buildings.md)

## Context

The world phases closed on 21 December. The creature phase comes next, and
the creature had no home it could use. Its cabin was one authored model,
the entity `ent_000020`. It had no inside, and it took no part in the
block world. The ruins and large rocks were models too, so nothing could
be taken from them.

Jérôme asked for a home the creature can live in, repair and take apart.
He wanted ladders as a general tool, and placed objects that can be picked
up again. The style comes from the voxel-look study, a set of measured
proportions and colours kept outside the repository.

## Decision

### The home, the ruins and the rocks are blocks

- A **template** is a small module beside the island's terrain source. It
  lists block cells and the objects that stand among them. The island
  export **stamps** each template: it writes the cells into the terrain.
  The island is still one export, rebuilt from source.
- The **cottage** stands on the cabin's 8 × 10 footprint. It is 15 blocks
  (7.5 m) tall, because a door of 1.2 to 1.4 creature heights needs a
  doorway of 6 blocks. It uses existing building materials only.
- The six ruin walls, the watchtower, the arch, the altar, the 28 large
  boulders and the 3 sea stacks are stamped at their old places. With the
  cottage that makes 41 stamps.
- No block is protected. The creature can dig any block of its home and
  build it back.
- The cabin model and the six old prop models are deleted, with their
  scenery entries.

### Seven opening objects

The door, three windows, the bed, the table and the lantern are placed
objects, `ent_000032` to `ent_000038` in that order. The bed takes over
`sleep` and `rest` from the cabin. The lantern gives the same work light
as a torch, 300‰ within 3 m. The door is walk-through: walking goes
through the gap in the wall, and the door never blocks it.

### Ladders

- `furniture.ladder` is a walk-through object of one block. A new object
  property, `climbable`, marks it.
- A ladder needs a solid block behind it, and below it a solid block or
  another ladder. Otherwise `place` is refused with `no_support`. Digging
  the block behind a ladder is refused with `would_unsupport`. So no save
  can hold an unsupported ladder.
- **Every ladder cell with four clear cells for the body is a place to
  stand.** The creature can stop there and place, dig, build or pick up.
  A `move_to` whose goal is a ladder cell ends in exactly that cell.
- Climbing runs at walking speed, and the route length counts the height.
  An interrupted climb leaves the creature on the ladder, and the next
  move starts from there.
- The recipe is by hand: 2 planks and 1 rope make 4 ladders. A creature
  needs ladders before it has a workbench.
- Walking without ladders is unchanged. The pinned oak walk kept its
  digest.

### Picking up

`pick_up` returns a placed object to the pack in 3 seconds, within 2 m of
its box. It is refused, in this order, when the target is:

| Refusal | When |
| - | - |
| `unknown_target` | the creature cannot see it |
| `not_pickable` | it is not a placed object |
| `target_out_of_range` | it is too far |
| `inventory_full` | there is no room for the item |
| `job_pending` | it is a station with a running or ready batch |
| `in_use` | another creature rests, sleeps or crafts on it, or any creature stands on the ladder or on one above it in the run |
| `would_unsupport` | another ladder rests on it |

An entity ID is never issued twice. If a picked-up object's number is
above the world's counter, the counter moves up to that number. So after
the trip lifts the table, `ent_000037`, the table it puts back is
`ent_000039`.

### Keeping the rest of the island still

- **Scenery IDs come from a ledger**, `assets/source/terrain/scenery-ids.json`.
  Each prop is keyed by its asset and position and keeps its number. A
  removed prop's number is retired and never given to another prop. IDs
  still ascend in the export, but with gaps.
- **Geology stays out of every ruin and rock.** The manifest has one
  `geology.protected` box for each, from bedrock to its top, as the old
  props had. The cottage and one boulder need none: they stand inside the
  protected home and quarry.
- **The cover rule.** A stamp leaves out any block that would cover the
  open face of ground outside its own box, and everything it would write
  above that block. Geology sorts ground into exposed and buried by its
  open faces and picks ore veins across the whole island from those lists.
  Covering one face would move veins everywhere.

An overlay test compares the new export with the old one. It finds 2,030
changed cells inside the 41 stamped boxes and none outside. The other
1,323 props keep their IDs and places, and the 1,181 plants and 37 bodies
of water are the same.

### What the viewer decides

None of this is world state, and the server never sees it.

- **Brushes and edges.** Seven building materials draw a tiled pattern of
  2 to 4 study colours. It repeats every 3 to 8 blocks and is anchored to
  world coordinates. Corners, wall tops, eaves and ridges get their own
  tone from the neighbouring blocks.
- **The see-through bubble.** While the creature is indoors and the camera
  is near, a round hole opens round it in the walls and roof between it
  and the camera. It opens whether or not the camera follows, in any
  building with a roof and walls, with or without eaves. When the house
  goes, for example because its roof is taken off, the hole and its light
  go at once. The `C` key closes an open hole, or opens one anywhere, and
  another press returns to the automatic rule. Doors and
  windows are cut with their wall. Other furniture is never drawn partly
  cut: it stays whole, or fades as a whole when it hides the creature.
  Shadows keep the whole house. The plan had a level slice instead, which
  cut everything above one height. Jérôme rejected it on 22 December and
  asked for a bubble round the creature.
- **Animations.** Each clip is chosen from state the server already sends:
  the activity, sleep, energy, movement and nearby objects. No contract
  changed for them. The body may be drawn away from the server's position
  when the creature is in a bed, on a seat or on a ladder. The entity and
  its picking stay at the server's position.
- **Lily pads** float at their pond's level.

## Versions

| | Before | Now |
| - | - | - |
| Protocol | 9.3.0 | **9.4.0** |
| Actions law | 8 | **9** |
| Navigation rules | `symbios-navigation-v2` | **`symbios-navigation-v3`** |
| Checkpoint | 19, 17 sections | 19, unchanged |
| Block format | 3 | 3, unchanged |
| Island export fingerprint | `98ad73bf18b58032` | `0a934a588af3a329` |

Weather 2, rain 3, soil 6, liquids 10, vegetation 5, resources 1 and
workshop 1 are unchanged. The creature's asset is version 5.

**Use a fresh store.** The protocol, the actions law and the bundle (the
manifest, the export and the asset catalog together) all changed. Old
saves are refused, and there is no migration.

## Known limits

- **The watchtower's plateau cannot be reached on foot.** Cliffs of three
  or more blocks surround it, and a walk climbs one. The creature needs
  ladders: the home trip places three up the east cliff, then fourteen up
  the tower. Adding steps would change the island and repeat its gates.
- **The trap screen was changed after it failed.** `worldlab traps` looks
  for ground that cannot drain. It reported 36 columns of the tower's
  floor, because it judged each column by its highest block. It took the
  beam over the doorway for a wall. The flood now runs through open cells,
  six faces at a time, so water passes under a beam.
  - The evidence came from the kernel first. In 4.5 hours of the heaviest
    rain the weather allows, the tower floor held at most 6 mm of water,
    and none half an hour after. With the doorway filled, it held 146 mm.
    The test held the air at 12 °C, because the island opens in winter and
    the rain fell as snow. Snow and its melt on that floor are judged only
    by the flooding check of the three-year runs.
  - New fixtures still fail a closed pit, roofed or not.
  - A one-time comparison found that only those 36 columns were judged
    differently. That comparison was not kept, so no test repeats it.
  - `tools/islandmap` keeps the old rule, for colouring its map only.
- **The cover rule costs 56 blocks on 12 stamps.** All stand beside higher
  ground. One boulder, at (132, 59, 92), keeps 1 of its 6 blocks, five
  lose about half and one a quarter. The rest are four ruin walls and a
  sea stack. The rule tests every ground block, which is more than geology
  needs.
- **The door, bed, table and lantern have no recipe.** The creature can
  move the ones it has. It cannot make more.
- **Steps snap in height.** In Go, a sideways step onto a ladder cell at
  another height changes the height at once, like a step on the ground.
  Only climbing changes it gradually. In the viewer, a half-metre step on
  the ground still moves the body in one frame, as before. Climbing and
  stepping off a ladder are drawn smoothly. A sideways step onto a ladder
  was not looked at.
- **A closed door is drawn across the doorway,** and the creature walks
  through it.
- **The bubble is for indoors and the doorstep.** A creature that stands
  outside behind a house stays hidden.
- **Only walls, roofs, doors and windows are cut.** Trees, other props,
  plants, and the ladders on a cut wall stay whole.
- **A very small hut can stay closed.** In a hut two blocks deep and at most
  three wide, the cells in front of the doorway open only when the creature
  walked in, not right after a seek or a page load. A hut one block deep
  never opens. No bed fits in either.
- **Digging the roof open closes the bubble.** If the creature removes the
  roof block right over its head, or in a hut of at most 3 × 3 a wall block
  beside it, the hole closes until the block is back or the creature moves
  under cover. The `C` key still opens it.
- **The ruins' extra stone is counted, not tested.** A census finds about
  2.8% more exposed stone blocks and rock yields on the island, and 32
  more blocks within 16 m of the door, all in the cottage's own base. The
  scarcity trial uses a separate small plot and cannot measure this.

## Consequences

- Gates and measurements are in the
  [gate record](../superpowers/evidence/2026-12-21-plan6/gate.md). This
  ADR claims none that are still pending there.
- The [home trip](../superpowers/evidence/2026-12-21-plan6/home.md) joins
  the World Lab full suite as its 177th run. The
  [W4 closing check](../reviews/2026-12-20-world-lab.md) compares against
  176 runs, so it is historical and runs from checkout `49da723`.
- Every later change to a template, the manifest or the catalog moves the
  bundle, and with it the recorded trips' hashes.
- The mind gained only what the new action kind forces: one case in its
  action mapping and one word in its prompt.

## Alternatives

- **Templates as world data, stamped by Go at load.** A creature could
  later read them. The starting world would then be defined in two places,
  and Go would stop checking the export's fingerprints.
- **Building the house by script at tick 0.** The opening would depend on
  a script, stock and recipes.
- **Protected home blocks.** Jérôme ruled them out. `pick_up` frees the
  cells under furniture instead.
- **The level slice.** It hid the sleeper behind the remaining walls, or
  removed most of the house when set lower.
- **Exempting ore from the overlay test, or stamping after geology.** Both
  would have let veins move. The cover rule keeps them still.

## Open

- Jérôme's approval of the look with the second bubble and the new
  animations, of the gates, and of the merge.
- Whether the watchtower's plateau should get steps.
- Recipes for the door, bed, table and lantern.
