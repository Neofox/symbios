# Wild crops along the south trail

**Pre-W2.2 record.** These views show the island before the [redesign](../../../adr/0023-island-redesign.md). The south trail and its plants are gone; the re-recorded [crop walk](walk.md) harvests north of home. The views were not re-shot.

The [installed island](../../../../worlds/island/manifest.json) opens with 32 new fruiting plants. Walk south from home. The trail passes between nine blue flax plants and eleven golden wheat plants. The meadow west of the trees holds eight white herbs. Four mushroom plants grow on the ledge under one round tree.

![The trail runs between blue flax and golden wheat. The meadow and forest edge are uphill.](fields.png)

| Flax west of the path | Wheat east of the path |
| --- | --- |
| ![Tall blue flax in a loose clump](flax.png) | ![Golden wheat with green stems](wheat.png) |
| **Herbs near the ledge** | **Mushrooms in the shade** |
| ![White flowers in two clusters beside the meadow step](herb.png) | ![Red caps under the tree on the ledge](mushroom.png) |

White flowers and red mushrooms no longer appear as cosmetic scatter. The Go test visits each support and checks the first noon at tick 108,000. All four mushroom supports receive 192 permille light under `scn_001151`. The profile allows 30–500. The images show the daylight replay. Simulation readings come from the Go kernel.

## Reproduce the views

Run `rtk proxy pnpm --filter @symbios/web dev --host 127.0.0.1 --port 5188 --strictPort` and open [the day replay](http://127.0.0.1:5188/?stream=day&seek=118&rate=0.01&quality=balanced&dpr=1&hud=0). The captures used headless Chrome through the web package's Playwright dependency at 1024 × 640. Both capture passes reported zero page errors and no scene warnings. These are visual checks only.

In the viewer console, after `window.symbios.ready` becomes true, use the desired camera row.

```js
const views = {
  fields: [[3, 1.5, 43], 19],
  flax: [[0, 1.4, 43.333333333333336], 6],
  wheat: [[7.681818181818182, 1.4, 44.90909090909091], 6],
  herb: [[-8, 1.4, 35], 6],
  mushroom: [[-0.4, 2.24, 30], 2.9, 1.30, 0.37],
}
function showCrop(name) {
  const [target, height, yaw = 0.45, pitch = 0.74] = views[name]
  window.symbios.scene.rig.go({ target, height, yaw, pitch, perspective: true }, true)
}
showCrop("fields")
```
