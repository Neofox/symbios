# ADR 0026 — Clouds from the world's weather, and real lamplight

Merged on 23 December 2026 at Jérôme's word. It becomes accepted when he has
seen the look and approved it. It changes the viewer and two models. The
kernel, the contracts and the island's blocks stay as they are.

[Design](../superpowers/specs/2026-12-22-block-world-7-light-and-sky-design.md) ·
[Plan](../superpowers/plans/2026-12-23-block-world-7-light-and-sky.md) ·
[Look](../superpowers/evidence/2026-12-23-plan7/look.md)

## Context

The world has had clouds and wind since W2, and the viewer showed neither.
Its one light number, `daylight`, already holds the sun's height, the season
and the clouds together, and the viewer dimmed a low sun a second time with
it. Lamps lit the ground through walls. Jérôme turned down a painted glow in
the windows: "it would be better if there was actual light in the house".

## Decision

### The light of a day

- The sun's height alone sets a clear day's light. The viewer divides the
  clouds out of `daylight` by the kernel's own law, 1 − 0.75 × cover. What is
  still missing against a clear sky dims the day: a season, or a sensor.
- The sun's light fades out before the moon's fades in, so shadows never jump
  from one side to the other. A low sun's light comes from up to 11 degrees
  higher than its disc, or level ground would get none.

### Clouds

- A cloud's shadow takes 75% of the sun's light and nothing of the sky's. The
  share of the ground in shadow equals `cloud_cover`. On average that is the
  kernel's law again, so there is no second dimmer.
- The pattern is a pure function of simulated time, cover and wind speed.
  Three noises drift at 1.5, 4 and 9 m/s, and the wind sets their mix. A drift
  summed up from past winds would depend on when a viewer joined.
- The world names no wind direction. The viewer uses west-south-west.
- Played too fast to follow, the pattern fades into its average.

### Lamps

- **Six point lights always exist,** dark or not, and go to the burning lamps
  nearest the view. The number of lights is compiled into every material, so
  a lamp that comes on compiles nothing.
- **Two of the six cast shadows, and a lamp under a roof is lit only with one
  of them.** A third such lamp keeps its glowing glass and lights nothing. No
  lamp shines out through a wall.
- A lamp outdoors beside a house gets a shadow that no roofed lamp needs, so
  that it does not shine in through the wall.
- A lamp's shadow is drawn from the blocks, the placed objects and the
  creatures, not from trees and grass. It is drawn again only when one of
  those changes, or a creature within reach moves, and at most thirty times a
  second.
- **A roofed lamp's light hangs toward the middle of its room,** at most a
  quarter of its reach from the lamp, and never out through a window, a door or
  the bend of a room. The cottage's lantern stands on the
  floor in a corner, below the sills, and from there its light would leave
  the windows only upward.
- At night the viewer turns colours blue-grey. That is moonlight, so it no
  longer touches what a lamp lights.
- An asset part named `glass` is drawn see-through and casts no shadow.

## Consequences

- The window and the lantern changed the asset catalog, and with it the
  bundle ID. A durable world needs a fresh store. The recorded trips keep
  every command, tick and event; only identities that contain the bundle
  moved.
- The lantern's drawn reach (11 m) and the reach its rule gives plants (3 m)
  are now different numbers. The rule did not change.
- Lamplight is matte: the voxels show no highlight from a lamp. three.js's own
  formula cost more than the rest of the frame's light together.
- The shaders replace pieces of three.js 0.187's own. Each replacement fails
  loudly when a new version moves its place.

## Known limits

- The stream carries the weather of the spawn quadrant only, so the whole
  island shows that quadrant's clouds.
- With two roofed lamps in view, a lamp outdoors beside a house has no shadow
  left and shines in through the wall.
- Water and falls take no lamplight.
- The sun follows the hour, not the season. Winter days are dimmer, not
  shorter.
- A tree or bush between a window and the ground casts no shadow in the light
  that leaves it.
