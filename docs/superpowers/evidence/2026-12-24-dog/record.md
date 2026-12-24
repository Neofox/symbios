# A dog, a chest and a stove: what was checked

24 December 2026. [ADR 0034](../../../adr/0034-chests-finds-books-and-the-sky.md) and
[ADR 0035](../../../adr/0035-a-dog-and-a-stove.md) say what was built. This is what was run on it.

![The dog keeps its distance, has got used to the creature, and is its friend](three-moods.jpg)

## Tests, on the final state

| What | Result |
| - | - |
| `internal/world` | 759 passed |
| `internal/mind` | 109 passed, 2 studies skipped |
| `cmd/worldlab` | 221 passed |
| All other Go packages | passed |
| Postgres suites | passed |
| `apps/web` | 1,224 passed, types and build in order, 124 asset files match |
| `make smoke` | passed. A run beside three other test suites failed: the viewers' downloads were so slow that they saw the water at two different heights and not at three. |

`node scripts/creature-proofs.mjs --trips`: PROOFS

## What the tests with a real model showed

[Three creatures lived a morning](../2026-12-23-creature/s11-trial.md#what-was-wrong) with the
real models. That is where these came from:

- A full pack stood in the way of everything else. Its hands now set down a chest that it
  carries, or lay aside what it has least of, up to four things in one step. In the lab a careful
  creature's pack was full 17% of the time, and 53% before.
- A recipe that failed for want of room counted as a failure, and the creature learned that
  nothing comes of logs. It does not any more.
- It tried at most four of each thing together. A chest takes six planks and a stove six
  cobbles, so it could never have found either. Now it tries up to six.
- `place` asked for every cell of a thing to be in reach, so no door could be set down from the
  ground. Now the base has to be.
- To look at a shy dog it walked up to it. Now it looks from where it is.

## The independent review

It found nine faults, all reproduced with tests but the documents, and all are fixed with tests of
their own: a dog called Élan made the mind impossible to save, the dog jumped back and forth for
ever at shallow water, a mind was told that what lies for the dog is food, walking away from a
strange dog counted as chasing it, a bottle could be taken along unread, a creature learned of a
meal 85 m away, a second chest was never set down when the first was full, the creature slept
outside when the northern lights ended before it had looked up, and four statements in the
documents were wrong.

## Not checked

- Nobody has listened to the dog, the drum, the fire, the rain or the thunder.
- The pictures here are made-up scenes. On the living island the dog has not come ashore yet.
- One dog adds roughly 0.3 ms CPU and 0.7 ms GPU a frame, measured on a busy Mac. Phones were not
  tried.
- Bread, pies and soups have no model of their own, so the paw looks empty when they are fed to
  the dog.

| | |
| - | - |
| ![By the fire at night](by-the-fire.jpg) | ![With a stick](carries-a-stick.jpg) |
