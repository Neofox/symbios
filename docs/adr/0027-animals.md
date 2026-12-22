# ADR 0027 — Sheep and rabbits

Merged on 23 December 2026 at Jérôme's word ("bunnies? Sheep? ... I want the
world to be READY for the creature so go ham. Merge and push everything in main
as you are doing them"). It becomes accepted when he has seen the animals and
approved them.

[Design](../superpowers/specs/2026-12-23-animals-design.md)

## Context

The world phases built weather, water, soil, plants and a workshop, and left
animals out: they would need rules no plan had written
([world-first plan](../superpowers/plans/2026-12-10-world-first.md#65-whether-to-add-fauna-or-flora-species-now)).
The creature phase comes next, and the creature would have been the only thing
on the island that moves by itself.

## Decision

### An animal is not a creature

The new entity kind `animal` carries a species and a mode: `graze`, `walk`,
`rest`, `sleep`, `watch` or `flee`. It has no needs, pack, commands or mind.
The manifest lists the species with their speeds, distances and the sun
elevations between which they are awake.

### Animals law 1

The system `animals` runs every tick, after the workshop and before the
actions. An animal is awake while the sun stands between its two elevations. It
sleeps below them and rests above. Awake, it grazes and walks in straight lines
of at most 6 m to places drawn around where it opened. It walks by the
creature's own step rule, and only on dry ground under the open sky. When it
loses its ground it goes to the nearest such place.

It watches a creature that walks within one distance and flees any creature
within a shorter one. While a creature is close it starts no walk, and while it
is being gathered from it stands still.

### It changes nothing but itself

An animal eats no plants and drinks no water. Growing plants, geology, liquids
and the creature's paths ignore it. Only a new block or a new blocking object
cannot be put where it stands. The block under it can be dug and the bed
under it sown: it finds other ground. Every animal draws from a random stream of its
own, seeded from the world's seed and its ID.

So the climate gates of [ADR 0023](0023-island-redesign.md) still hold for the
island. World Lab leaves the animals out of its climate experiments, as it does
the creature. `TestAnimalsChangeNothingElse` runs the island with and without its
animals side by side and compares the state hash of everything else.

### Wool

An animal can hold a resource, as a resource node does. A sheep has up to 3
`material.wool`, taken one at a time with `gather` and a knife. One grows in
about 16 hours. The loom spins one wool into two thread. By hand it
becomes a block of `felt`, which the workbench can dye.

## Versions

| | Before | Now |
| - | - | - |
| Protocol | 9.4.0 | 9.5.0 (`animal`, `animals`) |
| Actions law | 9 | 10 (`gather` takes from an animal) |
| Animals law | | 1 |
| Checkpoint | 19, 17 sections | 20, 18 sections (`animals`) |

The order at the end of a tick is resources 1 → workshop 1 → animals 1 →
actions 10. The bundle is new, so a world needs a fresh store.

## Consequences

- Thread, cloth, a bag and a bed no longer depend on flax alone.
- The creature sees animals like any other entity, with what they do. They take
  up places among the 32 entities it can see.
- Their number never changes. An animal cannot be hurt.

## Alternatives

- **A creature without a mind.** It would have brought needs, a pack and
  commands that nothing uses, and every rule for creatures would have had to
  ask which kind it meant.
- **Animals that eat plants.** They would change how plants compete, and need
  new limits and new three-year runs in five climates.
- **Animals only in the viewer.** The creature could not see, meet or shear
  them.

## Open

- Births, deaths and food, as one plan.
- Whether the creature can tame, lead or feed them.
