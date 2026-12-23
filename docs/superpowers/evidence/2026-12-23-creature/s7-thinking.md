# Models and money: what was run

23 December 2026, Apple M2 Pro, branch `creature-foundations`. The
proofs use made-up models. The measurement at the end asked the real ones.

## Proof 9: money cannot run away

- `TestMoneyCannotRunAway`: 2,000 questions of all three kinds to a made-up provider
  on this machine that answers, fails, is busy, breaks off, answers nonsense and
  refuses in turn. The limit is $3. What was charged never passed it, and once it was
  reached the provider was not called again.
- `TestWhenAThoughtFails`: 14 ways to go wrong. Each makes exactly one request. What
  the provider turned away costs nothing, what nobody can account for stays charged
  in full, and the log holds neither the key nor the question.
- `TestAnOverrunStopsEverything`: a request that costs more than the most it could
  is charged as it is, and nothing more is asked.
- The same ledger checks run in memory and on PostgreSQL 17.4. In one of them 40
  callers in two different months race for a trial with room for 10. Exactly 10 get in.
- `TestItLivesOnWithoutModels`: with models off, without money and with errors, it
  lives six hours as well as ever and asks at most 14 times.

## Proof 11: every layer does its share

`TestEveryLayerDoesItsShare`, three lives of two island days on the real island.

- Things it did came from all five layers.
- After three kinds of block that were not food it holds that blocks are not food.
  From then on it never asked about a block again, also not about kinds it first met
  later.
- It asked far less often about strange things on the second day than on the first.
- Each life, with its answers, lived again from its record was the same life.

An island day takes some 10 questions, most of them judgements.

## Proof 6, a model's half: an idea is no knowledge

`TestAnIdeaIsNoKnowledge`: a model that calls everything food. 44 things were called
that. The creature tried them, found 8 right and 36 wrong, and holds nothing to be
food that it has not eaten.

`TestWithHelpAndThenWithout`, for proof 12: a model's idea led to the first toy.
Then no model answered any more, and in six days it made 35 more by itself.

## Proofs 3 and 5, with thoughts under way

`TestDyingLosesNothing`, once with the life in a directory and once in Postgres. Mind
and world are killed again and again while questions are open. No question was asked
twice, no action was done twice or lost, and the life lived again from its record,
late answers and refusals included, was the same.

## Found on the way

- The first version asked about each new thing by itself: 45 questions a day, and
  half of them small thoughts. Now strange things wait until there are several.
- "Materials are not food" became a rule although it had eaten berries, because the
  exception came before the rule. A family's rule is now read off all it has tried,
  so one exception ends it.
- Five skills that failed for want of stone cost five deep thoughts. Now they share
  one question.
- The earlier ledger refused a cost above its reservation and so would have counted
  less than was spent.
- Playfulness no longer showed in an hour, because a playful creature was not drawn to
  animals it had not met. Now it is.
- It bit a sheep, which walked away. It leaves animals alone now.

- When everything it wanted came to nothing for a while, resting included, the mind
  crashed, and crashed again at every start. It now waits a moment instead.
- "No plant is food" could hold for good after three bad ones, though one in six is.
  It now puts a rule of its own to the test about twice a day. Of 12 creatures 8 came
  to that rule, and all 8 found out better within ten days.

## A second review

A reviewer who had not seen the reasoning read the code for money, keys and saving. It
found seven defects, and reproduced most. All are fixed, each with a test that failed
first, except the third, which is a setting and a rule in the documents.

1. The crash above.
2. A price left out of the price file read as free, and then no limit held.
3. Nothing said how to begin a new life without dropping the ledger.
4. The library took its address from the shell. A setting meant for another tool would
   have sent the key there.
5. A bite that came too late counted as "not food".
6. A question cut off by a crash was asked again under a new name.
7. Absurd usage numbers overflowed the cost.

With these changes rules about crops are learned as before: over 16 creatures 7.6
trusted rules on average in step 6, 7.7 before the review and 6.8 now, from 2 to 15 in
single ones. The test of rules had used one lucky creature. It now takes three.

## What a thought really costs

The same afternoon, with Jérôme's key and his word on the prices: 11 typical questions
from two days of a life in the lab, seed 3, asked once each.
`go run ./cmd/worldlab questions -seed 3`, then `go run ./cmd/mind -ask`.

| | Questions | Tokens in | Tokens out | Cost each | Estimate | Seconds |
| - | -: | -: | -: | -: | -: | -: |
| Judgement, `gpt-6-luna` | 6 | 756–1,467 | 0 | $0.0001 | $0.0005 | 0.3–1.8 |
| Small thought, `gpt-6.1-terra` | 3 | 676–2,046 | 119–146 | $0.0022 | $0.009 | 4.5–5.3 |
| Deep thought, `gpt-6.2-sol` | 2 | 1,176–1,627 | 330–445 | $0.0070 | $0.09 | 8.1–9.2 |

All eleven cost $0.0216. An island day of some ten questions comes to 2 or 3 cents.

- **A judgement pays for its evidence once for each question.** 1,286 tokens for 7
  questions on some 170 tokens of evidence fit nothing else. The reservation covers it.
- **Did the ideas make sense?** Held against the island's rules, by hand:
  - *Judgements:* all nine firm answers were right: doors, tables, beds, lanterns,
    windows, rope, an old oak and scenery are no food. It never said yes, and gave plums
    and apples 0.5. It hears only `scenery.plum`, which is the name of a tree.
  - *What gives what, and what is food:* 7 of 11 right. The four wrong ones all look for
    twigs on trees that have none.
  - *What goes together:* none of 4. From names alone that is guessing.
  - One deep thought found out that the stool failed for want of six twigs.

**The questions then learned to describe.** Each kind now comes with what sort of thing
it is and what the creature has seen growing on it, and an idea can be about many of one
thing, as rope is of reeds. The same life was asked again, 13 questions for $0.0385:

| Is it good to eat? | Name only | Described |
| - | -: | -: |
| Apple tree | 0.50 | 0.93 |
| Plum tree | 0.50 | 0.70 |
| Herb | 0.50 | 0.33 |
| Shrub | 0.46 | 0.12 |
| Round tree | 0.49 | 0.11 |

Of 16 ideas of what goes together, some of them the same, two can be made here: many
twigs, a stool, and thatch and rope, a roof. The others, like a basket of reeds and twigs,
are sensible, and this island has no such recipe. The creature finds that out by trying.

## A day worth watching

The first creature with real models lived in the viewer, and Jérôme saw it "running
around trying to catch the bunny that walk faster than him". Its record agreed: one
attempt to get near a rabbit ran for ten minutes, and after it the creature sat down 33
times in a row because no walk seemed worth the way. The tests had asked whether it
learns and survives, and never what its day looks like.

`TestItsDayIsWorthWatching` now does: nine creatures, two of them at the far ends of
their leanings, three hours each.

| | Before | Now |
| - | -: | -: |
| Longest chase | 600 s | 30 s |
| Longest run of idle rests | 50 | 0 |
| Time standing by things | 0–63% | 1–19% |
| Way it went | 1.3–12.6 km | 7.6–12.5 km |

- It gives up when it comes no nearer for ten seconds, and does something else instead.
  A kind that got away twice it watches from where it is. The playful still make a dash.
- When nothing holds it, it takes a walk. It rests after eight minutes up, not before.
- It asks about a thing when it stands near it and can see what grows on it, and holds
  off its bite for the third of a second that an answer takes.
- What bears something is a family of its own: that rocks are no food says nothing about
  a tree full of plums.
- It uses its knife on a sheep. Four of nine creatures had shorn one within three hours,
  with a knife that they had made themselves.
- A rule about crops that nothing has borne out for fifteen days fades.

## Still open

- Eleven questions are few. Whether 0.8 and 0.2 are the right limits for a judgement
  needs more of them.
