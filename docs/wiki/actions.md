# Creature actions

At build time this guide loads the installed island and asks Go for the first creature’s observation. The mind worker accepts bounded observations. The island currently follows scripted commands while the production decision loop awaits the world gates.

The creature gets weather from its own region. It can recognize visible ground and plant condition bands. The [private lab inspector](/lab) also shows exact water depth, groundwater, nutrients and the cause of plant stress. These measurements stay out of the creature’s observation.

## Finding a seam

A creature sees exposed floors, cliffs and fresh cuts. It can dig a visible face within reach, even through water. A replacement with a different material invalidates the old dig. In [World Lab](/lab#what-grows-back) the creature travels between two sites to find coal and iron.

## Harvesting a plant

Go accepts either a named entity or a scenery ID for a gather. Check the [species and stage](/world#scenery-yields) and the target’s visible products. Select the exact `itemType` for any species with several gather products, even when only one is available. Taking `seed.oak` from a fruiting oak spends the same crop that could otherwise disperse. It can [sow the seed](/plants#sowing-a-garden) on a suitable bed.

The standalone model provider still checks gathers against visible scenery only. Scripted commands can also harvest the named berry bush and oak. Go checks stock, reach and inventory again before crediting the yield. If fruit disappears during a gather, the action cannot silently substitute another product. Clearing a trunk removes the owner, so another stem on the same bed requires a new target.

## Collecting the right batch

The [workshop](/recipes) shows recipes the creature can make here and now, and ready pickups separately. To start a hand recipe, use `craft` without a station. To load a kiln, include its visible entity ID. The creature must be within 2 m of its rotated box. Go checks again at the start and finish of the action.

At tick 71,540 the creature submitted a load with command `cmd_trial0099`. After the kiln became ready, it issued **a new command**, `cmd_trial0113`. These are the two `action` values on the [recorded trip](/lab#replay-the-workshop).

```json
{
  "kind": "craft",
  "recipeId": "recipe.charcoal_twig",
  "stationEntityId": "ent_000005"
}
```

```json
{
  "kind": "craft",
  "recipeId": "recipe.charcoal_twig",
  "stationEntityId": "ent_000005",
  "collectLoadId": "cmd_trial0099"
}
```

The pickup takes one second. It names the original load so a late request cannot take a later batch of the same recipe. A full pack leaves the charcoal in the kiln. Free space and try again with a fresh command ID.

## Choosing a tool or a site

- Select one carried `toolItemType` explicitly. The knife is required for sap and the workbench. It halves reed gathering time. The spade halves soft-ground digging, the pick halves rock and ore digging time, and the axe halves tree clearing. Tools stay in the pack.
- Use `place` for objects and stations. Each cell of the rotated box must be visible and within 2 m. The base needs solid support, and the entire space must be clear. A [ladder](/home#ladders) needs a solid block behind it instead, and solid ground or another ladder below. Placement takes three seconds. Use `build_block` for [walls and roofing](/materials).
- Use `pick_up` to return a placed object to the pack. Name a visible object within 2 m of its box. It takes three seconds and needs room for the item. A station with a running or ready batch stays put, and so does an object another creature rests or sleeps on or has reserved for a craft. A ladder stays while a creature stands on it or above it, or while another ladder rests on it. The object's entity ID is never issued again.
- Use `move_to` to climb. Name the ladder's cell and the creature stops there, at walking speed all the way. It can then `dig`, `build_block`, `place` or `pick_up` from the rung.
- Try to `eat` or `drink` anything in the pack, and eat straight from anything in reach, wild plants too. Food is used up. Anything else is not, and the creature learns that it is no food.
- Each `plant`, `water`, `eat` or `drink` takes two seconds. A [draw from a pool](/water#one-litre-at-a-time) also takes two seconds. Inspecting an entity takes one second and returns only its public appearance.
- Rest for 1 second to 1 hour, sleep for 1 minute to 12 hours (default 1 hour), or wait for 0.1 to 600 seconds. World time keeps running. The four needs stay fixed.

The table gives configured time limits. The actual duration depends on the action, selected tool and recipe. The list at spawn comes from the opening observation.

<!--@include: ./.generated/actions.md-->

<!-- sources:worlds/island/manifest.json internal/world/observe.go internal/world/actions.go internal/world/pick_up.go internal/world/ladder.go apps/mind/src/openai/provider.ts -->
