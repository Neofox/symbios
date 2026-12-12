# Creature actions

At build time this guide loads the installed island and asks Go for the first creature’s observation. The mind worker accepts bounded observations. The island currently follows scripted commands while the production decision loop awaits the world gates.

The creature gets weather from its own region. It can recognize visible ground and plant condition bands. The [private lab inspector](/lab) also shows exact water depth, groundwater, nutrients and the cause of plant stress. These measurements stay out of the creature’s observation.

<!--@include: ./.generated/actions.md-->

<!-- sources:worlds/island/manifest.json internal/world/observe.go internal/world/actions.go -->
