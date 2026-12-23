# ADR 0030 — Fishing, warmth and quiet time

Built on 23 December 2026, after Jérôme's messages of that evening:

> "It should also have time of inactivities, like rest, take a nap, go fishing?? (Let's
> do that !!) instead of thinking all of the time"
>
> "Looks like pip is complaining that's it's cold even inside his house. We don't have
> any way to make heat right now, do we? And being indoor doesn't seem to change the
> felt temperature"

[Plan](../superpowers/plans/2026-12-23-creature-foundations.md#s9c-quiet-time-fishing-and-warmth) ·
[Record](../superpowers/evidence/2026-12-23-creature/s9c-quiet.md)

## Context

The creature asked a model for a thought every minute or two for as long as it was
light. Nothing in the world was made for doing nothing. It also felt the air of its
quarter of the island, whatever stood round it: the same frost in bed as on the hill.

## Decision

- **Fishing is an action.** `fish` casts a carried rod once into any water that is not
  under ice, up to 5 m away, the sea too. A cast takes 20 seconds and always
  completes. A `fished` event says what hung on the line, or that nothing did.
- **Fish live in the sea and in every body of at least 5,000 litres.** A cast brings
  something up two times in ten, twice as often while the sun stands low, and half as
  often again in rain. Of a hundred catches 84 are fish, ten a reed and six a twig.
  The world keeps no count of the fish. What limits a catch is the time it takes.
- **Chance comes from the world's own stream** (`State.Rand`), and only at the end of a
  cast into water that holds fish. Nothing else drew from it before, so every earlier
  recording stays the same.
- **Felt warmth is worked out for one body when it looks round,** and is stored nowhere:
  the air, less the wind, plus the sun. Walls in most directions at the height of its
  head keep the wind off, and with a roof they pull the air nine tenths of the way
  towards 19 °C. A bed and a fire add to it, up to 26 °C. It does the body neither good
  nor harm.
- **A shut door is a wall,** for the wind and for a fire's warmth, and so is a window. The
  kernel keeps no open or closed door ([0025](0025-buildings-ladders-pick-up.md)), so a
  door counts as open while a creature is in it. Sight and light still ignore doors.
  (24 December 2026: until then a fire outside warmed the room behind a shut door, and a
  house held only six tenths, towards 16 °C. In frost its own home felt cold to it.)
- **A campfire is a station.** Three cobbles and two twigs make one by hand. It burns
  twigs, planks or logs by the kiln's law of fuel (two points a minute), for 4, 6 or
  12 minutes, and leaves one piece of charcoal. Fish, soup and tea cook on it. It
  gives light only while it burns, and a burning kiln warms as well.
- **The mind puts its thoughts aside.** After 18 to 26 busy minutes it takes a break of
  its own accord, or a thought asks for one. It rests, naps or fishes for some minutes,
  and no model is asked until that is over. A letter's bell ends a rest, though not a
  nap.

## Consequences

- Protocol 9.8.0 and actions law 13. The checkpoint keeps format 22: nothing new is
  stored. Worlds from before need a fresh store.
- A log can burn now: it has 8 points of fuel. Only the new recipe names it as fuel.
- A mind is not told that a fish is food. The door calls it `material.fish`, as it does
  with every food ([0028](0028-a-mind-outside-the-world.md)).
- Rain does not put a fire out, and a fire sets nothing else alight.

## Alternatives

- **Fish as animals in the water.** Swimming, a stock and its renewal would need a part
  of the save and a law of their own. That can still come when it matters.
- **A cast that ends when something bites.** Every timed action has a length that is
  known when it begins, and a restart checks that.
- **A need for warmth.** The four needs stand still in this phase. A creature that can
  feel cold and do something about it is enough.
