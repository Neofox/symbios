# S9c — quiet time, fishing and warmth

23 December 2026, on the branch `creature-foundations`.
[Decision](../../../adr/0030-fishing-warmth-and-quiet-time.md) ·
[Plan](../../plans/2026-12-23-creature-foundations.md#s9c-quiet-time-fishing-and-warmth)

## Proof 18: it is not always busy

Three lives with a made-up model, five hours each, with a rod in the pack
(`TestItIsNotAlwaysBusy`):

| Life | Quiet | Breaks | Caught | Questions, of them in quiet time |
| - | -: | -: | - | -: |
| 2 | 22 % | 28 | 21 fish, 3 reeds | 218, none |
| 3 | 19 % | 23 | 20 fish, 5 reeds | 220, none |
| 5 | 24 % | 9 | 17 fish | 214, none |

A question that goes out in the very moment in which a break begins does not count.

| Check | Result |
| - | - |
| A thought wants to fish for six minutes | it walks to the water, casts 18 times in six minutes, and its next thought hears how it went (`TestItGoesFishing`) |
| A letter comes after six minutes of a rest of fifteen | rest and fishing end, a nap goes on (`TestWhatEndsItsRest`) |
| It carries a campfire and logs | it sets the fire down, lights it, sits by it and feels 14 °C instead of frost (`TestItLightsAFire`) |
| No rod, no campfire, no wood | it says what is missing |

## Fishing in the world

| Check | Result |
| - | - |
| 600 casts into the pond | 137 bites, 141 expected: 120 fish, 9 reeds, 8 twigs. The same casts again give the same world (`TestWhatALineBringsUp`) |
| Every water of the island | something bites in the sea and in bodies of 5,000 litres or more, and nowhere else. A small pool does not even ask chance (`TestWhereFishLive`) |
| Sun and rain | 20 % a cast by day, 40 % with a low sun, half as much again in rain (`TestWhenFishBite`) |
| Under ice, with a full pack, too far, not a rod | refused, or ends without a change |

## Warmth

A windy night at −5 °C (`TestAHouseKeepsTheColdOut`, `TestACampfire`):

| Where | Feels like |
| - | -: |
| On the yard | −8.7 °C |
| In the cottage, beside the bed | 5.8 °C |
| In the bed | 12.8 °C |
| On the yard, beside a burning campfire | 8.3 °C |

A fire of three logs burns for twelve minutes, warms less with every step away from it
and not at all from 5 m on, and leaves one charcoal. Then it grills a fish.

## What the real model makes of it

Two made-up moments, asked three times in all, for $0.0015:

> "This wind is getting under my skin. I have enough stones and twigs for a fire, and
> I'd rather warm up than wander around shivering."

It made a campfire, set it down, lit it and rested by it for ten minutes. With a rod in
its pack it went fishing at the sea, and at the pool, and told a sheep to keep its
woolly feet out of its fishing spot.

## Found on the way

- At first one of the three lives caught nothing in five hours. It fished in the nearest
  water, and that was often a puddle. Now it goes farther for wide water.
- It reached for the first tool in its pack to shear a sheep. That could be a flute.
- With a full pack it tried to dig fourteen stones in one moment.
- The tests of its hands and of its thoughts count its breaks apart now, since no
  thought is to lead it then. The limits in them are the same as before. One test
  lets it try twice to dig where a rock turns out to stand: it cannot see how far
  a rock reaches.

## How the living creature kept its island

New laws need a fresh world, and it had just built itself a shelter against the cold.
So the new build made a fresh opening and replayed the old log from its first event, as
a restart does: 3,551 events of three hours, each compared with the logged one, and all
the same. The blocks, the things and its pack were identical too. That works as long as
new laws only add something, and it takes no code: a store with the old log and the new
opening as its only checkpoint.
