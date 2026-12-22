# Overnight, 22–23 December 2026

Jérôme went to sleep with "feel free to continue and execute plan 7 and/or 8 by
yourself", and then: "I want the world to be READY for the creature so go ham.
Merge and push everything in main as you are doing them". This page lists what
landed on `main`, what still waits for him, and what he can turn back.

## What landed

| | What | Record |
| - | - | - |
| Plan 6 | The home of blocks, ladders and `pick_up`, every gate passed | [gate](../superpowers/evidence/2026-12-21-plan6/gate.md) |
| Plan 7 | Clouds from the world's weather, warm dusk, a lantern that lights the room and never shines through a wall | [look](../superpowers/evidence/2026-12-23-plan7/look.md), [ADR 0026](../adr/0026-light-and-sky.md) |
| Plan 8 | The smoke test checks the viewer's own copy of the world against a live runtime, through a restart | [plan](../superpowers/plans/2026-12-23-block-world-8-acceptance.md) |
| Recipes | 14: a table, bed, door and lantern; soup, tea and pies | [recipes](../wiki/recipes.md) |
| Animals | Five sheep and six rabbits, wool and yarn | [record](../superpowers/evidence/2026-12-23-animals/record.md), [ADR 0027](../adr/0027-animals.md) |
| Materials | Felt and dyed felt | [animals](../wiki/animals.md#wool) |
| Viewer | The island in open sea, fireflies of the right size, a door that swings once, a card and **follow** for animals, a `meadow` view | [record](../superpowers/evidence/2026-12-23-animals/record.md#also-changed-in-the-viewer) |
| Contracts | A decision can name every plant the world can grow | [follow-ups](../superpowers/plans/2026-12-10-world-first.md#12-architecture-follow-ups-from-the-december-11-review) |
| Tidy-up | Unused code out; each navigation snapshot costs 7% less | |
| CI | The World Lab's tests have a job of their own | `make test-lab` |

Both recorded trips were recorded and verified again after each change that
touched the island. All 540 and 14,759 events stayed byte-identical every time.

**A world needs a fresh store**: the protocol is 9.5.0 and the save format 20.

The full World Lab suite ran through the night on plan 6: 176 of 177 rows
passed, and the last is the control that must fail
([gate](../superpowers/evidence/2026-12-21-plan6/gate.md#the-other-re-runs)).
It was not repeated on the recipes, animals and felt.

## What waits for Jérôme

1. **His look at light and sky**, merged before he judged it live. Best at dusk
   by the cottage: `?stream=day&view=cottage&seek=340`.
2. **His look at the animals**: the live island, `?view=meadow`.
3. **Plan 6's rulings 1, 3 and 7** and its gates, in the
   [review record](2026-12-21-buildings.md).

## What he can turn back

- Animals eat nothing, never multiply and never die. Anything more needs a plan
  of its own (A2 and A3 in the
  [design](../superpowers/specs/2026-12-23-animals-design.md)).
- A rabbit runs from 6 m, a sheep steps aside at 0.9 m.
- Wool grows back at one piece in 16 hours, and one piece makes two threads or
  one block of felt.
- The decisions at the top of
  [plan 7](../superpowers/plans/2026-12-23-block-world-7-light-and-sky.md).

## Seen, and left for him

- **Snow can end in a straight line.** Weather is decided for each quarter of
  the island, so on a cold morning one half can be white and the other green.
  Blending the quarters would change the climate, and needs new three-year runs.
- **The current mind cannot shear a sheep.** It only gathers from scenery. That
  is noted for the
  [creature phase](../superpowers/plans/2026-12-10-world-first.md#51-deferred-explicitly).

## What was left alone

Hunger, thirst and tiredness still do not change by themselves, and the mind is
untouched. Both belong to the creature phase, which starts with a conversation.
