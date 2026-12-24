# ADR 0033: Holes in the ice, and whether the rain reaches a body

**Status:** Accepted, 24 December 2026.

> "Fix the pond drinking issue, allow him to make a hole with tools idk"

## Context

Still water freezes in winter ([ADR 0022](0022-four-seasons.md)). Since then a creature could
drink straight through closed ice, for the actions never looked at it. That was noted as open.
[ADR 0032](0032-needs-and-one-weather.md) said the opposite, that nobody can drink from ice.
That was wrong of the world and right only of the mind, which left frozen water alone. So a
thirsty creature had no way in winter, and a careless one had no need of any.

The same day the creature said that "the rain still finds every gap in my shelter", 75 m away
from it and without a drop falling. Nothing had ever told it whether it gets wet.

## Decision

- **Closed ice keeps everybody from the water** (`frozen`): no drink, no litre to carry, no line.
- **`break_ice` opens one cell** within two metres, with something hard from the pack: a tool or
  a block of hardness 4 or more, so a cobble will do. It takes 48 seconds divided by the
  hardness, 6 with a pick and 12 with a cobble. What is softer is refused (`too_soft`).
- **At a hole one drinks, draws water and fishes.** Nobody can stand on it, and nobody breaks
  the ice that somebody stands on (`in_use`).
- **It freezes over after three hours** when the air is as cold as it takes to freeze a pool, and
  goes with the ice when the pool thaws. A body has 64 at most.
- **A hole belongs to its body of water**: `WaterBody.holes`, in the fingerprint after a 2 byte.
  The event is `blocks_changed` with cause `ice`, as for every change of the ice, with the
  creature that did it.
- **A body feels** `roofed`, `rainedOn` and, under a roof, `openSides`: in how many of eight
  directions no wall, window or shut door is near. All of it is worked out when it looks, and
  nothing is stored.
- **Its hands see to it.** When it drinks, draws or fishes and only ice is near, it breaks a hole,
  and looks for a stone first if it carries nothing hard. Open water up to 100 m farther off is
  less work.

## Consequences

- Protocol 10.1.0 and actions law 15. The checkpoint keeps format 22, with a list of holes beside
  the ice when there are any.
- A world without a creature is bit for bit what it was, so the climate gates hold.

## Alternatives

- **A block of ice as the yield.** It would have to melt, and give its water back to the ledger.
- **Water that never freezes at the shore.** Easier, and there would be nothing to do.
