# Creature actions

At build time this guide loads the installed island and asks Go for the first creature’s observation. The mind worker accepts bounded observations. The island currently follows scripted commands while the production decision loop awaits the world gates.

The creature gets weather from its own region. It can recognize visible ground and plant condition bands. The [private lab inspector](/lab) also shows exact water depth, groundwater, nutrients and the cause of plant stress. These measurements stay out of the creature’s observation.

## Finding a seam

A creature sees exposed floors, cliffs and fresh cuts. It can dig a visible face within reach, even through water. A replacement with a different material invalidates the old dig. In [World Lab](/lab#what-grows-back) the creature travels between two sites to find coal and iron.

## Harvesting a plant

Go accepts either a named entity or a scenery ID for a gather. Check the [species and stage](/world#scenery-yields) and the target’s visible products. Select the exact `itemType` for any species with several gather products, even when only one is available. Taking `seed.oak` from a fruiting oak spends the same crop that could otherwise disperse. The creature can carry those seeds. It cannot yet plant them.

The standalone model provider still checks gathers against visible scenery only. Scripted commands can also harvest the named berry bush and oak. Go checks stock, reach and inventory again before crediting the yield. If fruit disappears during a gather, the action cannot silently substitute another product. Clearing a trunk removes the owner, so another stem on the same bed requires a new target.

<!--@include: ./.generated/actions.md-->

<!-- sources:worlds/island/manifest.json internal/world/observe.go internal/world/actions.go apps/mind/src/openai/provider.ts -->
