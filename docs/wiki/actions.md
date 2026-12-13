# Creature actions

At build time this guide loads the installed island and asks Go for the first creature’s observation. The mind worker accepts bounded observations. The island currently follows scripted commands while the production decision loop awaits the world gates.

The creature gets weather from its own region. It can recognize visible ground and plant condition bands. The [private lab inspector](/lab) also shows exact water depth, groundwater, nutrients and the cause of plant stress. These measurements stay out of the creature’s observation.

## Harvesting a plant

Check the [species and stage](/world#scenery-yields) and the visible products on the target scenery. Select the exact `itemType` for any species with several gather products, even when only one is available. Taking `seed.oak` from a fruiting oak spends the same crop that could otherwise disperse. The creature can carry those seeds. It cannot yet plant them.

For a model proposal, the Mind checks that the plant is visible and that the proposed product matches an available gather yield, even for a single-product plant. Go checks stock, reach and inventory again before crediting the yield. If fruit disappears during a gather, the action cannot silently substitute another product. Clearing a trunk removes the owner, so another stem on the same bed requires a new target.

<!--@include: ./.generated/actions.md-->

<!-- sources:worlds/island/manifest.json internal/world/observe.go internal/world/actions.go apps/mind/src/openai/provider.ts -->
