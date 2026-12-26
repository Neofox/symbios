# Creature actions

At build time this guide loads the installed island and asks Go for the first creature’s observation. A creature acts by a script of commands, or by a mind that connects to the world.

The creature feels the same weather as the whole island. It can recognize visible ground and plant condition bands. The [private lab inspector](/lab) also shows exact water depth, groundwater, nutrients and the cause of plant stress. These measurements stay out of the creature’s observation.

## Finding a seam

A creature sees exposed floors, cliffs and fresh cuts. It can dig a visible face within reach, even through water. A replacement with a different material invalidates the old dig. In [World Lab](/lab#what-grows-back) the creature travels between two sites to find coal and iron.

## Harvesting a plant

Go accepts either a named entity or a scenery ID for a gather. Check the [species and stage](/world#scenery-yields) and the target’s visible products. Select the exact `itemType` for any species with several gather products, even when only one is available. Taking `seed.oak` from a fruiting oak spends the same crop that could otherwise disperse. It can [sow the seed](/plants#sowing-a-garden) on a suitable bed.

The standalone model provider still checks gathers against visible scenery only. Scripted commands can also harvest the named berry bush and oak. Go checks stock, reach and inventory again before crediting the yield. If fruit disappears during a gather, the action cannot silently substitute another product. Clearing a trunk removes the owner, so another stem on the same bed requires a new target.

## The hive and the wreck

Click or tap a tree, stone or structure in the viewer to see what it offers. The card updates as the island changes. It never orders the creature to act.

- **Wild hive.** Four pieces of honeycomb hang in the opening hive. Take a piece to eat, combine it with thread for a candle, or cook it with an egg, two flour and four twigs at the campfire. The crop can refill while the tree grows. Felling it trades the hive for logs and bark.
- **Giant mushrooms and flower banks.** Pick mushrooms and herbs over time, or clear the patch once for compost or dye.
- **Shipwreck.** Search it for a sea chest. Open the chest for a compass, old coins and glass. Taking the hull apart yields six planks, two ropes and an iron ingot. Dismantling first loses the chest.
- **Other finds.** Prise gemstones from crystals, take coal from the cave mouth or salvage furnishings from the cottage grounds. The [yield tables](/world#scenery-yields) show what remains after the last gather.

A quiet hive can still hold honeycomb. Bees fly in suitable weather, and the stock band shows how much comb remains. The creature must get close enough to discover what it can take.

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
- Use `place` for objects and stations. Each cell of the rotated box must be visible, and those of its base within 2 m, so a door can be set down from the ground. The base needs solid support, and the entire space must be clear. A [ladder](/home#ladders) needs a solid block behind it instead, and solid ground or another ladder below. Placement takes three seconds. Use `build_block` for [walls and roofing](/materials).
- Use `pick_up` to return a placed object to the pack. Name a visible object within 2 m of its box. It takes three seconds and needs room for the item. A station with a running or ready batch stays put, and so does an object another creature rests or sleeps on or has reserved for a craft. A ladder stays while a creature stands on it or above it, or while another ladder rests on it. The object's entity ID is never issued again.
- Use `move_to` to climb. Name the ladder's cell and the creature stops there, at walking speed all the way. It can then `dig`, `build_block`, `place` or `pick_up` from the rung.
- Use `build_block` in your own feet cell to rise by one block, if there is room for your head. `dig` the block you stand on to come down again. So a creature climbs as high as it has blocks.
- Use `inscribe` to write on a [sign](/recipes#sign), paint on an [easel](/recipes#easel) or carve a [stone](/recipes#carving) within 2 m. The more there is to it, the longer it takes, a minute and a half at most. Doing it again replaces what was there, and taking the object away loses it.
- A [book](/recipes#book) takes pages instead: each `inscribe` adds one, twelve at most. A [flag](/recipes#flag) can be painted like an easel.
- Use `play` with a carried [flute](/recipes#flute) or [drum](/recipes#drum) and a tune of up to a minute. Everybody who watches hears it.
- Use `fish` with a carried [rod](/recipes#rod) and name a surface cell of any open water within 5 m, the sea too. One cast takes 20 seconds. Something hangs on the line two times in ten, twice as often around sunrise and sunset, and more often in rain. Nothing ever bites in water of less than 5,000 litres.
- Use `break_ice` with something hard from the pack, a [tool](/recipes#pick) or a block such as cobble, on a surface cell of a frozen pool within 2 m. It takes 6 seconds with a pick and 12 with a cobble. At the hole one can drink, draw water and fish. In the frost it closes after three hours.
- Use `put_in` and `take_out` at a [chest](/recipes#chest) within 2 m: up to 64 of one item at a time. It holds 24 stacks. From close by one sees what is in it. While something is in it, nobody can pick it up.
- About once an hour something small turns up where nobody is looking: a shell, sea glass, driftwood, a starfish, a coin or a bottle on the beach, a feather in the meadow, a pine cone in the forest, a pebble by the rocks. `pick_up` takes it along, and what nobody takes is gone after three days. `inspect` a bottle first: there is a letter in it. A map has a riddle on it, and it leads to a box that was not there before. Pick the box up and open it with `craft`.
- Light a [campfire](/recipes#campfire) by loading it with 3 logs, 6 planks or 8 twigs. It burns for 12, 6 or 4 minutes, gives light and warms whoever is within 5 m. Take the charcoal out before you light it again.
- A tool wears out: a knife after 30 uses, an axe or a rod after 40, a spade or a pick after 80. The last use still works.
- Each new day some of the fresh food in the pack goes off, and half as much in a chest. Fish keeps about 2 days, berries 4, bread 5, apples 10. What is [dried](/recipes#dried-fish) keeps for good. What went off is good for [compost](/recipes#compost), the richest ground there is.
- A [stove](/recipes#stove) takes the same wood and burns for 96, 48 or 32 minutes, so it can heat a room. It warms no farther than a campfire, and not through a wall or a shut door.
- Use `handle_animal` to `call` an animal within 40 m, `feed` it something from the pack within 12 m, `stroke` it, `throw` something for it to run after, or give it a `name`. Any animal can be stroked and named. The rest only the [dog](/animals#the-dog) understands, and while it is strange it is shy.
- `rest` at the desk with the little computer in the cottage: to the world that is all it is. What the creature types there runs on a [computer of its own](/source/docs/adr/0031-the-creatures-own-computer.md.txt) that is connected to nothing.
- Use `post_letter` at the letter box to write to the visitors, and `inspect` it to read what they wrote. Its bell rings all over the island while a letter waits.
- Try to `eat` or `drink` anything in the pack, and eat straight from anything in reach, wild plants too. Food is used up. Anything else is not, and the creature learns that it is no food.
- Each `plant`, `water`, `eat` or `drink` takes two seconds. A [draw from a pool](/water#one-litre-at-a-time) also takes two seconds. Inspecting an entity takes one second and returns only its public appearance.
- Rest for 1 second to 1 hour, sleep for 1 minute to 12 hours (default 1 hour), or wait for 0.1 to 600 seconds. World time keeps running. Food and water fall while the creature is awake and more slowly in its sleep, and energy comes back with rest and sleep. At zero nothing worse happens.

The table gives configured time limits. The actual duration depends on the action, selected tool and recipe. The list at spawn comes from the opening observation.

<!--@include: ./.generated/actions.md-->

<!-- sources:worlds/island/manifest.json internal/world/observe.go internal/world/actions.go internal/world/pick_up.go internal/world/ladder.go internal/world/works.go internal/world/letters.go internal/world/containers.go internal/world/finds.go internal/world/trade.go internal/world/edit.go internal/mind/decide.go -->

## Songbook

Press **B** in the live viewer or choose **Songbook**. Pick a performance and press **Play**. The blocks show the notes from left to right, with gaps for rests. Click or drag across the paper to jump to another part. You can pause, stop or mute it. The creature carries on with its day.

**Copy link** points to one finished performance on this island. Anyone who can reach the same viewer can open the link. A creature can also invite you to listen through **Hear this tune** in a letter. You decide when playback starts.

**Save score** keeps a JSON file on your device. **Open file** reads a saved score locally. Keep a copy before changing islands if you want to hear it again. The visitor archive comes from the world’s record of completed performances, so it also includes older tunes. A performance cut short never goes in.

The creature can remember eight different scores at a time. At its computer it can save one, read it back later, or work on a copy. The files stay on its computer. To share a new version with visitors it first has to perform it.

## A place to paint

Gathered plants can give the creature an idea about colour. It can make dye, put up an easel or a flag and draw when it reaches the surface. If it already knows what to draw, it can keep that picture in mind on the way.

## The little boat

Now and then a little boat lies on the beach for one day. On its board stands what it wants and what it gives for that: six loaves of bread for a gramophone, say, or a dozen apples for glass. `put_in` brings it what it wants, from within 2 m, all at once or bit by bit. With the last thing you get what it promised, if there is room in the pack. What it has got it remembers, and it comes back for the rest. It comes more often once [the lighthouse](#the-old-lighthouse) shines. [Record](/source/docs/adr/0037-a-boat-that-trades.md.txt)

## The old lighthouse

On the headland in the south-east stands a stump with ivy. Whoever sees it also sees what its next part takes. `put_in` brings that there, from within 2 m, as little or as much at a time as one likes. When a part has all it takes, it stands.

| Part | Takes |
| --- | --- |
| The foot | 24 [cobble](/recipes#cobble), 3 [mortar](/recipes#mortar) |
| The tower | 24 [cut stone](/recipes#cut-stone), 4 mortar |
| The lamp room | 24 [planks](/recipes#plank), 6 [ladders](/recipes#ladder), 4 [ropes](/recipes#reed-rope) |
| The lamp | 12 [charcoal](/recipes#charcoal-twig), 8 glass, 2 [iron ingots](/recipes#iron-ingot-charcoal) |

It takes nothing else, and gives nothing back. Once the lamp is lit it shines every night, its beam goes round, and now and then a crate from a passing ship washes ashore.
