# ADR 0032: What a body needs, and one weather

**Status:** Accepted. Jérôme approved the [needs](../superpowers/specs/2026-12-24-needs-design.md)
on 24 December 2026 ("Ok that's good") and asked for one weather the same day: "I feel like it
should be the same weather everywhere on the island too no need for micro clima the island is
too small for that". **Changes:** [ADR 0013](0013-regional-weather-contract.md),
[ADR 0022](0022-four-seasons.md).

## Context

The world held four numbers for its creature, satiety, hydration, energy and health, and
never changed one. The viewer showed them as if they were real.

Each quarter of the island had weather of its own. So snow could end in a straight line, and
the viewer, which samples the southeast, drew rain where the creature does not live.

## Decision

### Needs

- **Three needs: food, water and energy.** `health` leaves the contract. Nothing could hurt
  the body, so there was nothing to tell.
- **The kernel moves them** in a system of its own, `needs`, law 1, once in a simulated
  minute, after `minds` and before `actions`. Awake an hour costs 10% food, 14% water and
  12% energy. Asleep it costs 4% and 5%, and gives 20% energy. Rest gives 3%. They are
  counted in whole millionths, so that every computer gets the same.
- **Eating, drinking and sleep fill them** (actions law 14). A thousand points of an item's
  nutrition are a full stomach. A drink gives a quarter.
- **An empty need does the body no harm**, and nothing in the kernel depends on one. A body
  that dozes without its mind misses nothing.
- **What comes of them is the mind's affair** (`internal/mind/needs.go`). It hears in words
  when one gets low, and then every forty minutes at most. When its thoughts are elsewhere
  its hands eat what it carries and knows to be good, or drink where it drank before, every
  quarter of an hour at most. When it is tired it takes breaks sooner, naps at any time of
  day and goes home earlier.

### One weather

- **All four quadrants draw the same random stream**, that of the southeast (weather law 3).
  So they always agree, and it rains, snows and freezes everywhere at once.
- **The quadrants stay in the records.** The World Lab measures by quadrant and lets rain fall
  on one alone. Taking them out would change every report and gain nothing.

## Consequences

- Protocol 10.0.0. The checkpoint keeps format 22. Worlds from before need a fresh store.
- The seasons keep the climate that they were judged by: one of the four series that passed.
  What is new is that it rains on all of the island at once. Three years in five climates
  test that. [Record](../superpowers/evidence/2026-12-24-needs/needs.md)
- In winter ponds freeze. This record first said that nobody can drink from ice. In truth the
  world let everybody drink straight through it, and only the mind left it alone.
  [ADR 0033](0033-holes-in-the-ice.md) closes the ice and lets a creature break a hole.

## Alternatives

- **A border that blends.** Each place would mix the weather of its neighbours. It would hide
  the line, and still rain here and not there on an island one walks across in minutes.
- **A slower or weaker body when it is hungry.** Then looking after it would come first, and
  making things second.
