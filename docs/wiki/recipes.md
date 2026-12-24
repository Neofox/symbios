<script setup>
import Clip from './components/Clip.vue'
</script>

# Crafting recipes

<p class="lede">While a log turns to charcoal in the kiln, the creature has a minute to make a loom, set up a mill and sort iron ore for the next firing.</p>

<Clip wide src="/media/workshop.mp4" poster="/media/workshop.jpg" alt="The creature loads a red kiln, moves to the workbench, sets down a loom and returns when a turquoise band appears on the kiln. The band vanishes on collection.">

Ticks **71,539–72,339** on Genesis Island. Five shots condense 80 seconds into 15. Each plays at normal speed, with gaps between shots and a short hold after pickup.

</Clip>

## Follow the charcoal

1. **Load.** At tick 71,560 the kiln takes [one log and two twigs](#charcoal-twig). The twigs burn. The log chars in restricted air.
2. **Leave.** The creature finishes making the [loom](#loom) at 71,629 and sets it down at 71,660. The mill goes up at 71,752, between shots.
3. **Return.** At 72,160 the turquoise band marks a ready batch. The creature walks back and collects the charcoal at 72,339. It can now [smelt iron](#iron-ingot-charcoal) for a pick.

[See the workshop by day and night in World Lab](/lab#the-workshop-by-day-and-night) or [replay the moment the kiln changes](/lab#replay-the-workshop).

## From a stone to a workbench

The opening pack holds three berries and two carrot seeds. The creature gathers a stone at the quarry and a twig from the oak to make a [knife](#knife). It splits a log into [four planks](#plank) and uses the knife to shape a [workbench](#workbench). The knife stays in the pack. Once the bench is on solid ground, it opens the way to four more stations.

| Station | What happens there |
| --- | --- |
| Workbench | Assemble tools, other stations and the furniture of a home: a [bed](#bed), a [table](#table), a [door](#door), a [window](#window), a [lantern](#lantern) and a [stool](#stool). |
| Loom | Spin flax into [thread](#thread) or [wool](/animals#wool) into [twice as much](#yarn), weave [cloth](#cloth) and sew a [bag](#bag). |
| Mill | Grind [grain into flour](#flour) for bread. |
| Kiln | Fire [bricks](#fire-brick), bake [bread](#bread-twig) or a [pie](#berry-pie-twig), cook [mushroom soup](#mushroom-soup-twig) and [herb tea](#herb-tea-twig), or reach higher heat for glass and iron. |
| Still | Ferment [juice](#juice) into a [drink](#fermented-drink) over one island day, even during sleep. |

The creature works at the bench, loom or mill for the full actor time. The kiln, the still and the [campfire](#campfire) each hold **one batch**. The creature pays for it when loading finishes. A ready batch occupies its station until the entire output fits in the pack and the creature collects it. [How a pickup identifies its batch](/actions#collecting-the-right-batch).

## Colours

Six dyes come from what the island grows and holds: [red](#dye-red) from berries, [blue](#dye-blue) from plums, [yellow](#dye-yellow) from wheat or sulfur, [green](#dye-green) from herbs, [black](#dye-black) from charcoal and [white](#dye-white) from limestone or salt. One dye colours four planks, four felts or four tiles.

## Working after dark

Cloth, windows, beds and lanterns need 100‰ work light. Under a roof, a window within 3 m can pass half the daylight if the pane faces open sky outside. At night a placed torch gives 300‰ within 3 m and a candle gives 150‰ within 1.5 m. A clear line to the work point matters. Only the strongest source counts.

The [local offers](/actions) change with the creature’s ingredients, retained tool, light, pack space and visible stations within 2 m. The list below is for readers.

<!--@include: ./.generated/recipes.md-->

<!-- sources:worlds/island/manifest.json internal/world/workshop_observe.go internal/world/craft_offer.go internal/world/work_light.go docs/superpowers/evidence/2026-12-15-w6/trip.md -->
