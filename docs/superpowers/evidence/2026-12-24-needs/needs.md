# Needs, one weather, and rain that one sees

24 December 2026, on the branch `pip-needs`.
[Decision](../../../adr/0032-needs-and-one-weather.md) · [Rules of the needs](../../specs/2026-12-24-needs-design.md)

## What Jérôme had noticed

| He said | It was so because |
| - | - |
| "I feel like I always see him thirsty" | Nothing in the world ever changed the four numbers. They had stood at 62, 31, 74 and 98 % since the first tick. |
| "I don't see the rain or the snow falling" | The viewer drew it in the southeast quarter alone, and the cottage stands in the southwest. Even there it was 70 to 500 threads one pixel wide, and nothing from a camera higher than 45 m. |
| "The same weather everywhere" | Each quarter had a weather of its own, so snow ended in a straight line. |

## Its body

One island day each, by its own rules alone and without a model (`TestItLooksAfterItself`):

| Life | Bites | Drinks | Time spent on it | Under 30 %: food, water, energy | Under 5 % |
| - | -: | -: | -: | - | - |
| 3 | 43 | 26 | 2 min | 0, 201, 192 min | never |
| 5 | 39 | 22 | 2 min | 0, 193, 169 min | never |
| 8 | 37 | 23 | 1 min | 0, 194, 136 min | never |
| 13 | 50 | 23 | 2 min | 0, 195, 189 min | never |

An island day has 720 minutes. Bites include what it tastes out of curiosity.

- It is told in words, at most every forty minutes, and never a number
  (`TestItSaysSoNowAndThen`).
- When it is busy its hands eat or drink between two steps, without a model
  (`TestItsHandsFeedIt`).
- Tiredness was to fall by 16 % an hour in the proposal. With that these lives were tired for
  a third of the day, so it falls by 12 %.
- The World Lab's auditor works the needs out by itself, from the minutes and what was eaten,
  and compares them after every action of both recorded trips.

## Rain and snow

![Rain on the yard, made-up weather](rain.jpg)
![A downpour over the cottage, made-up weather](downpour.jpg)
![Snow over the cottage, from a real runtime](snow.jpg)

They fall wherever the camera looks, from the closest view to the whole island, slanted with
the wind, and land on the highest block or the water. A room, the ground under an eave and the
lee of a wall stay dry. Tree crowns are not blocks, so drops pass through them.

| Hardest weather, median of one update | Before | Now |
| - | -: | -: |
| Node, over the pond | 0.05 ms | 0.29 ms |
| Browser, at the creature, rain and snow | | 0.3 and 0.5 ms |
| Browser, the whole island, rain and snow | | 0.9 and 1.2 ms |

Frames stayed at 8.3 ms, with one draw call more. It was not measured on a tablet.

How often it falls in the first year of the installed island, in samples of five minutes:

| | Spring | Summer | Autumn | Winter |
| - | -: | -: | -: | -: |
| Rain or snow | 15 % | 6 % | 26 % | 14 % |
| of it snow | 8 % | 0 % | 7 % | 99 % |

Half of all showers last ten minutes or less, one in ten more than 35, and the longest 110.

## Its first thirst

An hour after the switch the creature was thirsty for real and did not drink. Its own record,
lived again, showed three faults in its mind and none in the world:

| Fault | Now |
| - | - |
| Its hands had set out for the brook. Four seconds later a thought arrived and replaced everything it was at, the drink too, and its hands wait a quarter of an hour before they try again. | A thought leaves alone what its body needs, and comes after it (`TestAThoughtDoesNotStopItsDrink`). |
| A question names fourteen places. Ten of them were "where you planted apple seed" and four were its buildings, so it was never told of the brook 26 m away. | The nearest water that it can drink is always named, and of its sown beds two at most (`TestItKnowsWhereTheWaterIs`). |
| It thought "look at water", and its hands did not know what that is. | They know water, pool, pond, brook and the like. |

With these three it set out again, and three more showed themselves:

| Fault | Now |
| - | - |
| It rested by the fire, thirsty, for eight minutes at a time, for a rest is one step and its hands tend it only between two. | From a rest it gets up, and rests on after its drink (`TestItGetsUpForADrink`). |
| It remembers where it last stood beside a water. For one pool that place lay fourteen metres away from it. It walked there, took itself to have arrived and reached for water that was far off. | It goes on to the water that it sees, forgets the wrong place, and steps closer when it cannot reach (`TestItFindsTheWaterThatMoved`). |
| It stood at a bank, did not see the water below and took the pool for gone, with all it knew of it. | Water does not walk off: only when it is missing twice is it gone (`TestAHiddenPoolIsNotGone`). |

It had concluded that "the old pool was no help", and in its own eyes that was so. At 11:42 it
drank, its water went from 17 to 42 %, and it went back to its fire. Since then it drinks its
fill when it is at the water (`TestItDrinksItsFill`). The four lives of
`TestItLooksAfterItself` could not show any of this: they had no model, had planted little and
were a day old. **Every one of these faults was older than its needs. Nobody saw them, because
nothing came of not drinking.**

## Three years in five climates

Recorded on 24 December 2026 with the code of `c6f9640e`, then replayed by the independent
check from the first tick to the last.

| Seed | Replayed | Criteria | Summer drying, worst quarter (reported only) |
| - | - | - | - |
| 20261207 | 180 days, every one matched | 8 of 8 | 16.3% |
| 20261208 | 180 days, every one matched | 8 of 8 | 16.0% |
| 20261211 | 180 days, every one matched | 8 of 8 | 13.5% |
| 20261219 | 180 days, every one matched | 8 of 8 | 11.8% |
| 20261220 | 180 days, every one matched | 8 of 8 | 12.2% |

The eight criteria are build, climate, species, spring, winter, flooding, stocks and repeat.
Snow, ice and frozen ground are reported and pass too. Summer drying is reported, asks for
less than 5%, and has never passed: with four weathers the worst quarters lay between 14.9%
and 19.4% ([gate record](../2026-12-18-island/gate.md)). It is milder now.

## Pip keeps its island

The live store was translated once, by hand, and not by the program: the schedule and the
protocol of its last save, the needs without `health`, and the southeast's weather for all
four quarters. Compared before and after: all 28 things and every one of 2,296 chunks of
blocks are the same, and the creature's memories, words and works are too.

One thing went wrong on the way. The mind's own save held the last thing it had seen, `health`
included, and the new mind refused it. Its body dozed for two minutes. The same value was
taken out of a copy, the new mind read the copy and wrote it again byte for byte, and only
then was it put back. The rehearsal had covered the world alone. **The next one has to take
the mind along.**

## Checks

| | Result |
| - | - |
| World, 740 tests | pass |
| Runtime, 105; door, commands, contracts, blocks, gatekeeper | pass |
| World Lab, 221 | pass |
| Both recorded trips | verified; [the workshop trip](../2026-12-15-w6/trip.md) was scouted again, and three plants have other numbers |
| Mind, 83; its models and its live loop | pass, 2 skipped, which are studies that run only when asked |
| Postgres: store, runtime parity and restarts, the mind's database, dying | pass |
| Viewer, 1,062, types and build | pass |
| End to end (`make smoke`) | pass |

The weather moved, so numbers that tests had pinned moved with it. The four tests that need
rain, or snow on two nights, got a climate that has it. The breached lake and pond end in the
same rivers and pools, some litres apart.
