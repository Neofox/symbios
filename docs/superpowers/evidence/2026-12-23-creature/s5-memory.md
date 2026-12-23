# The mind's memory: what was run

23 December 2026, Apple M2 Pro, branch `creature-foundations`.

## What it holds

| Part | What | How it forgets | Room |
| - | - | - | -: |
| Kinds | What it learned of each kind of thing: what it tried, how often, how often it went well | It lasts | 400 |
| Places | Single things, where they are, what there was to take, where it stood beside them | An animal is uncertain after an hour, a crop after three island days, a thing after sixty | 300 |
| Moments | What happened to it, with a weight from 0 to 1000 | Below 500 it fades while the creature sleeps, one island day later. Over the room, the lightest go | 200 |
| Ground | Squares it has been to | After twenty island days | 1,500 |

The room is what is left after a sleep. During a day it can hold more.

## Proof 7: it forgets in bounds

`TestItForgetsInBounds`: 40 island days in a small made-up world, about 5 seconds.
Of 114,639 actions, 75 moments are left. The whole mind takes 86 KB after 5 days, 91
after 20 and 90 after 40. Its first meal and the day that food turned bad, chosen
beforehand, are still there. What faded left what it taught: for each kind and each
thing it did, it still knows how often it did it and how often that went well, and
each number is right.

Two bugs planted on purpose were caught: a sleep that forgets nothing, and one that
forgets what mattered.

`TestItGrowsUncertainAndIsPutRight`: everything it had come to like disappears one
night. It goes back, finds things gone, notes it, and no longer remembers them
there.

## It finds its way home

`TestItFindsItsWayHome`, on the real island. Every creature that has been to the bed
of the cottage during the day sleeps in it that night, from as far as 109 m away. Of
six lives with the mind of step 5 those were five. With step 6 three, because they
spend more of the day making things elsewhere.

At first only two of six did. They remembered where the bed is, went there in
a straight line, and stood outside the wall. Now it remembers where it stood when it
was beside a thing, and goes back to that spot.
