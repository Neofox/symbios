# The mind's core: what was run

23 December 2026, Apple M2 Pro, branch `creature-foundations`.

## A day of six characters

Six lives of six hours each in the lab, from the same morning on the installed
island (`MIND_HOURS=6 MIND_SEED=n go test -v -run WatchALife ./internal/mind`):

| Seed | Curious | Careful | Patient | Playful | Walked | Squares seen | Kinds met |
| -: | -: | -: | -: | -: | -: | -: | -: |
| 1 | 658 | 809 | 530 | 173 | 3.6 km | 491 | 36 |
| 2 | 575 | 776 | 397 | 407 | 4.8 km | 688 | 51 |
| 3 | 684 | 446 | 268 | 102 | 10.9 km | 1,477 | 51 |
| 4 | 510 | 309 | 470 | 819 | 12.0 km | 1,652 | 49 |
| 5 | 928 | 872 | 822 | 819 | 4.9 km | 737 | 45 |
| 6 | 866 | 442 | 762 | 224 | 9.5 km | 1,350 | 51 |

A square is 4 m wide. "Walked" adds up steps along both axes, so it is somewhat
more than the way itself. Each life took 15 to 23 seconds with six at a time.

## Proof 3: a mind that dies loses nothing

`go test -run TestDying ./internal/mind/live`: the mind was killed 30 times,
before writing an input down, before living it and before asking, and the world 7
times without a word. Of 92 actions each was taken on once, under the name and
with the meaning the mind gave it, and the mind knew how each ended. Four looks
that never were left nothing behind. Lived again from its record, the life was the
same to the byte. Three bugs planted on purpose were each caught.

## Proof 5: the same start gives the same life

`TestTheSameStartGivesTheSameLife`: two lives of an hour from one seed have the
same events and the same mind, and another seed has others.
`go run ./cmd/worldlab life` and `verify-life` do it for any length.

## Proof 8: character shows

`TestCharacterShows`: 6 starts, one hour each, all else equal. At least 5 of 6 must
go the way the leaning says. Three did in all 6, and the playful in 5. Over the 6
starts together:

| Leaning | Measured | Low | High |
| - | - | -: | -: |
| Curious | ground seen, in squares | 823 | 2,592 |
| Careful | times it watched first | 0 | 535 |
| Patient | moments it stayed | 286 | 1,655 |
| Playful | animals followed | 0 | 23 |

Playful is the weakest: it shows only where an animal is near.

The first version of the patient leaning failed this test, showing in 2 of 6. The
leaning was changed, not the test.

## Live

With the world at four times its speed and the mind as a program of its own, a
record takes 5.6 MB an island day once packed, and the program 26 MB of memory.
