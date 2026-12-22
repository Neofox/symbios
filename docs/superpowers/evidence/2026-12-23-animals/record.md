# Sheep and rabbits — record

**Date:** 23 December 2026 · **Machine:** Apple M2 Pro, 16 GB, while the World
Lab suite kept seven cores busy · [ADR 0027](../../../adr/0027-animals.md) ·
[Design](../../specs/2026-12-23-animals-design.md)

![The flock on the west meadow](flock.jpg)

![A rabbit at rest by the pond](rabbit.jpg)

## Animals change nothing else

| Check | Result |
| - | - |
| The island with and without its 11 animals, side by side for ten days (4,320,000 ticks), comparing the state hash of everything but the animals every quarter day | Identical every time, 157 s |
| The island's pinned hashes at ticks 0, 3,001, 12,000 and 51,000, from before there were animals | Unchanged, with the animals left out of the hash |

```sh
SYMBIOS_ANIMAL_DAYS=10 go test -count=1 -v -timeout 40m -run TestAnimalsChangeNothingElse ./internal/world
```

`make test` runs the same comparison over six hours.

## What they cost

- All eleven take about 3 µs of a tick on average (`BenchmarkAnimals`), against a
  limit of 100 µs.
- A whole idle tick takes about 19 µs, and took 16 µs before
  (`BenchmarkIdleTick`, no checkpoint, three alternating runs). With a
  checkpoint every ten ticks there is no measurable difference.
- Drawing them, with the open sea below, changes no view's median GPU time by
  more than 5% against [light and sky](../2026-12-23-plan7/look.md), and every
  view holds 120 frames a second. Seven alternating page loads, three before and
  four now. One of the four spiked in its last two views, to 6.6 and 8.0 ms; the
  other three did not.

## Review

An independent review (Opus) ran the branch and broke its rules one at a time.
It found no fault in determinism, cloning or restoring: 24 checkpoints taken
during a chase all continued to the same hash. It did find ten things, all
fixed:

- World Lab could not record any run, because its contract still asked for
  checkpoint 19.
- A sheep kept the block under it from being dug and the bed under it from
  being sown.
- On a slope two animals could still stand in each other.
- An animal stayed in shallow water, and one that lost its ground while it was
  watching hung in the air for up to four seconds.
- A rabbit at the end of its range stood still instead of doubling back.
- Two descriptions and one declared dependency were wrong, and far animals made
  the sun's shadows redraw.
- Many rules had no test that would fail without them. Twenty deliberate
  breakages of the rules now each fail at least one.

A second, shorter review read the fixes. It found no blocker and three small
things, also fixed: the sea floor's fade could have tinted a dry pit near the
coast (the sea itself does it now), an animal with nowhere to go still said it
was running, and one under a roof could walk into a puddle.

## Also changed in the viewer

- The sea floor fades out before the edge of the world. It used to end in a
  dark square around the island (left: before, right: now).

![The island in open sea](open-sea.jpg)

- Fireflies keep their size in the world. They were four pixels wide from any
  height.
- The door waits about a second before it closes. For a creature that went out
  and crossed in front, it swung four times. Now it swings twice: open and shut.
- The page says what a selected animal is doing, **follow** (F) follows it, and
  the view list has a `meadow`.
