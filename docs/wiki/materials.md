# Block materials

Each entry follows the installed island palette. Several terrain surfaces yield the same inventory item when dug. For resources gathered from plants and props, see [scenery yields](/world#scenery-yields).

When water shares a face with a wettable block, that block registers wet contact. A block can also support standing water or store moisture in a [root zone](/world#root-zones). These properties are independent. For example, the island’s stone can support a pool even though it has no wet contact flag or soil reserve.

## Building with a harvest

A plank, a brick and a stone wall can all go straight into the world with `build_block`. To make a [brick wall](/recipes#brick-wall), first wet four clay with four litres of water and fire four batches. A fifth litre goes into [mortar](/recipes#mortar) with sand and clay. Digging the wall returns the wall. Its ingredients and the spent fuel stay spent.

[Wattle](#wattle-wall), [brick](#brick-wall) and [stone](#stone-wall) walls take two, five and six seconds respectively to dig by hand. A thatch roof catches rain on its top surface. On the [workshop trip](/lab#the-workshop-by-day-and-night) the bed below stayed sheltered during a 27 mm/h shower.

## What can grow back?

An oak can provide logs and bark on clearing. A new oak needs viable seed, suitable soil, enough light and room for its trunk. A species can disappear locally even with a nearby stand. Clearing leaves the seed bank on the surviving bed, while digging away the supporting soil exports that bed’s seeds and litter.

Flax, wheat, herb and mushroom are [ready to harvest](/roadmap#six-ingredients-on-the-south-trail) when the island opens. In the [three-year trial without a creature](/source/docs/superpowers/evidence/2026-12-15-pre-w6/persistence.md.txt), all four produced a second generation. By day 74, none had living plants or seeds left.

<!--@include: ./.generated/materials.md-->

<!-- sources:worlds/island/manifest.json -->
