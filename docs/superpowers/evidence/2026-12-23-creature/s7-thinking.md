# Models and money: what was run

23 December 2026, Apple M2 Pro, branch `creature-foundations`. No real model was
asked. Every model here is made up.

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

## Still open

- What a thought really costs, how good the ideas are, and whether 0.8 and 0.2 are the
  right limits for a judgement. That needs the real models. The questions for a first
  measurement are ready.
