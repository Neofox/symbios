# Plan 7 look: light and sky

**Date:** 23 December 2026 · **Status:** waits for Jérôme · **Branch:**
`block-world-7`

All pictures were taken in the Ardia browser from the `day` replay, held
nearly still. Each sheet shows five places (island, home, cottage, door,
horizon) at sunrise, noon, dusk and night (`seek=42`, `180`, `321`, `450`).
The replay has no rain, so the weather was set in the page: 30% cloud for the
clear sheets, 95% cloud and 9 mm/h of rain for the others.

## Before and after

| | Clear | Rain |
| - | - | - |
| Before | ![](captures/0-before-clear.jpg) | ![](captures/0-before-rain.jpg) |
| Sun, sky and clouds | ![](captures/1-sky-clear.jpg) | ![](captures/1-sky-rain.jpg) |
| With the lamps | ![](captures/3-all-clear.jpg) | ![](captures/3-all-rain.jpg) |

The replay was fully stopped for the "before" sheets, so no rain streaks show
there. The light is the same with them.

## Dusk at the cottage

| | |
| - | - |
| The creature comes home at dusk, and the door opens (`seek=322`) | ![](captures/2-lamps-door-at-dusk.jpg) |
| After sunset: outside, inside, the garden and home (`seek=346`) | ![](captures/2-lamps-after-sunset.jpg) |

## What to look at

Start the viewer with `pnpm --filter @symbios/web dev`, then open:

| Moment | Link |
| - | - |
| Dusk, the door opens and the light falls out | `http://127.0.0.1:5173/?stream=day&view=cottage&seek=318` |
| After sunset, the windows on the grass | `http://127.0.0.1:5173/?stream=day&view=cottage&seek=340` |
| Clouds drifting at noon | `http://127.0.0.1:5173/?stream=day&view=home&seek=170` |
| Sunrise from home | `http://127.0.0.1:5173/?stream=day&view=home&seek=30` |

## Points raised for the look

1. **Lamplight on grass reads yellow-green.** The light is orange and the
   grass is green. The lantern post by the path is untouched and is the
   greener of the two.
2. **The room is bright inside.** A dimmer room would also dim the light on
   the grass.
3. **A bright line shows over the shut door.** The leaf is shorter than its
   doorway, and the light comes through the gap.
4. **Night is darker than before,** so that the lamps count.
5. **At dusk the whole island turns olive** in the far view: an orange haze
   over green ground.
