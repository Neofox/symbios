# Animals — sheep and rabbits

**Date:** 23 December 2026 · **Status:** built ([ADR 0027](../../adr/0027-animals.md),
[record](../evidence/2026-12-23-animals/record.md)), written and built in one night at
Jérôme's word ("bunnies? Sheep? Idk ... I want the world to be READY for the
creature"). Every decision below is open to his veto.

## Goal

The creature should not wake up alone. A small flock of sheep grazes on the
home meadow and rabbits come out at dusk. They live by their own clock, they
notice the creature, and the sheep's wool is worth walking up to them for.

The [world-first plan](../plans/2026-12-10-world-first.md#65-whether-to-add-fauna-or-flora-species-now)
kept animals out of the world phase, because they need rules no plan had
written, and warned against them "as a shortcut to a living world". This is
the first step it left for later, and it stays a small one.

## Decisions

| # | Decision | Why |
| - | - | - |
| A1 | A new entity kind, `animal`, with its own small state: a species and what it is doing. | A creature has needs, a pack and a mind. An animal has none of them, and nothing that handles creatures should have to ask. |
| A2 | **Animals change nothing but themselves.** They graze without using up grass, and never touch plants, soil, water or blocks. | The five-climate island runs stay valid. An animal that eats plants needs new ecological limits and new three-year runs. |
| A3 | Their number is fixed. No births, no deaths, no hunting. | A population needs food, breeding and death to be in balance. That is its own plan. |
| A4 | They walk on the creature's own ground, one block at a time, by the same step rule: at most half a metre up or down, never into deep water. They stay out from under roofs and off ladders, and near where they opened. | One rule for what can be walked on. |
| A5 | They give way. No animal ever blocks the creature's path, water, a growing or sown plant, or a dig under its feet. Only a block or a blocking object cannot be put where one stands (`placement_blocked`, as today). | A sheep in the door must not trap the creature. |
| A6 | Sheep are out by day, rabbits around sunrise and sunset. Both rest in between and sleep at night. | Two clocks make the island look different at every hour. |
| A7 | Rabbits run from a creature within 6 m, at 3 m/s. Sheep only step aside within 0.9 m. Both watch a creature that walks near, start no walk while one is close, and a sheep that is being shorn stands still. | A rabbit should be hard to reach and a sheep easy. |
| A8 | A sheep carries up to 3 `material.wool`, taken with `gather` and a knife. A bare sheep is woolly again in four days. | The world's rules for resources that grow back already do this. |
| A9 | One wool spins into 2 thread at the loom. | Thread was only flax. Wool gives cloth, a bag or a bed without a field. |
| A10 | Every animal has its own random stream, seeded from the world's seed and its ID, and saved with it. | The same world gives the same day, also after a restart, and one animal more changes no other. |

## In the kernel

A new system, `animals` 1, runs every tick before the actions, so a gather
finds its sheep where the tick shows it. For each animal, in ID order:

1. If the ground under it is gone or flooded, it drops or moves to the
   nearest place to stand.
2. A creature within its alarm distance makes it flee, away from it.
3. Walking, it moves in a straight line toward its goal, checking each block it
   enters, and stops where one is no longer good ground.
4. Standing, when its time is up, it picks what to do next from the hour and
   its own random stream: graze, rest, walk somewhere near home, or sleep.

It emits no durable event: what an animal does is drawn from the stream, like
a creature's steps. Shearing is an ordinary `resource_changed`.

## Contracts and versions

- `animal.schema.json`: the species rules in the manifest, the state on an
  entity, and what an observation shows of it. Protocol 9.5.0.
- Checkpoint 20 adds the section `animals`: each animal's home, the place it
  walks to, how long it goes on, and its random stream.
- Schedule: … → workshop 1 → animals 1 → actions 10.
- A new bundle, so a fresh store.

## In the viewer

Two voxel models with a head, a body, four legs and, for the sheep, a fleece
that shows how much wool is left. One small controller moves them from their
speed and what they do: a walk or a hop, a lowered head, a nap.

## Checks

- Unit tests for every rule above: the same seed gives the same day; a restore
  continues it; no animal ever stands in a wall, in deep water or under a
  roof; rabbits get away and sheep let themselves be shorn; wool grows back.
- **A2 is proven, not claimed:** the same island with and without animals has
  the same plants, soil and water after several days.
- The home and workshop trips keep every command, tick and event.
- An idle tick stays under a tenth of a millisecond.

## Not in this version

Births, deaths, hunting, milk, taming, fences that hold animals in, animals
that eat crops, predators, sounds.
