# Block world plan 7 — Light and sky

**Date:** 22 December 2026 · **Status:** direction approved by Jérôme on
22 December ("yes"). The execution plan, with its tasks and tests, is
written when the work starts, after plan 6 is merged, on a new
`block-world-7` branch.

## Goal

Design around one moment: **dusk at the cottage.** The sun goes down, the
shadows are long, the lantern comes on, and warm light falls through the
windows and the open door onto the grass.

Only the viewer and two small models change. The island, its rules and the
creature stay as they are. There is no cutaway of any kind: a house hides
the creature, and one has to look for it.

## The parts, in order

Jérôme sees each part live before the next one starts, and can turn it down.

### 1. Look first

Pictures of the same places at sunrise, noon, dusk and night, in clear
weather and in rain, with the frame and GPU time of each view. Everything
later is compared with them.

### 2. Sun, moon and sky

- Tune the keys in `render/daylight.ts`. Dusk gets the most care. The fog
  keeps the horizon's colour.
- Candidates from the look study: noon zenith `#4a96de`, noon horizon
  `#d6edff`, noon sun `#fff0d2`.
- Keep the single fitted sun shadow (`render/sun-shadow.ts`). Cascades only
  if the pictures show ragged or missing shadows.

### 3. Clouds

- Soft cloud shadows drift over the island. Their amount follows
  `cloud_cover` and their speed `wind_speed`, both already in the
  environment the viewer receives.
- The world has no wind direction, so the viewer uses one fixed direction.
- The stream samples the weather of the spawn quadrant only (southeast), so
  the whole island shows that quadrant's clouds.
- Under a grey sky the sun is weaker, shadows softer, colours calmer.
  `daylight` may already carry part of that: check before dimming twice.
- The clouds themselves show only near the horizon, blocky like the rest.
  They never stand between the camera and the island.
- A pure function of simulated time and weather: the same moment always
  shows the same clouds, also after a seek, and nothing flickers.

### 4. Real light in the house

Jérôme turned down a painted window glow: "it would be better if there was
actual light in the house".

- **Lamps cast shadows.** Today they do not (`render/lamplight.ts`), so the
  lantern shines through the walls.
- **See-through panes.** `furniture.window` is one opaque part. Give the
  glass its own part, so the viewer can draw it see-through and leave it out
  of the lamp's shadow. The light comes out, and one can peek in.
- **Reach.** The lantern's light hint ends at 3 m. The room is 4 × 5 m, so
  raise it until it lights the room and the grass outside.
- **The door** already swings. Its leaf moves the light with it.
- **Budget.** Each shadowed point light draws six views. Only the few nearest
  lamps get shadows, redrawn only when something in their range moves. Keep
  the number of lights in the shader fixed: a lamp that comes on must not
  compile anything in the middle of play.

## What it costs

- The window and lantern models change the asset catalog, and with it the
  bundle ID. The home and workshop trips are recorded again and their hashes
  updated, in one go for both models.
- The five long island recordings should not need repeating: the simulation
  reads only footprints from the catalog, and those stay the same. The two
  trips must show identical commands, ticks and events to prove it. If they
  do not, stop and tell Jérôme.

## Checks

- Tests: the same moment gives the same clouds; no lamp light through a solid
  wall; light through a window and through an open door; the lamp budget
  holds; nothing compiles when a lamp comes on.
- No view more than 20% slower than after plan 6. Otherwise Jérôme decides.
- A review of the lamp shadows and the clouds, and one at the end.
- At the end: pictures by day, dusk, night and in rain, Jérôme's approval,
  then the merge.

## Not in this plan

Light that wakes or helps the creature, lightning, mirror-like water, new
lamps to craft, cutaways.
