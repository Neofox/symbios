# The creature's home

<p class="lede">The creature has a cottage of its own, and it is made of ordinary blocks. It can sleep there, take a wall apart and build it back, move the table, or climb up and mend the roof.</p>

<figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/look-2/cottage-day.png" alt="The cottage by day: pale wattle walls between dark log posts, a wooden door and a stepped terracotta roof." loading="lazy" /><figcaption>The cottage by day, on the yard where the creature starts.</figcaption></figure>

## A house of blocks

The cottage is 4 m wide, 5 m deep and 7.5 m tall. Its walls are [wattle](/materials#wattle-wall) between log posts, on a base of cobble. The floor is planks and the roof is clay tile. All of these are normal [materials](/materials), so digging a wall block returns that block, and `build_block` puts it back.

Nothing protects the house. The creature could take it down.

Seven objects furnish it: a door, three windows, a bed, a table and a lantern.

- **The bed** is a place to sleep and rest. The creature lies down in it.
- **The lantern** gives 300‰ work light within 3 m, like a [torch](/recipes#working-after-dark).
- **The door** swings open when the creature comes through and closes behind it. That is the viewer's drawing: in the simulation the doorway is always free.

<figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/final/door-out.png" alt="Twelve pictures of the creature leaving the cottage, from the front, from the side and from inside: the door swings outward, folds back against the wall, and closes once the creature has stepped down to the yard." loading="lazy" /><figcaption>Out of the door, from the front, the side and inside. Ticks 36,190 to 36,221 of the home trip.</figcaption></figure>

<figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/animations/sleep-night.png" alt="The creature asleep on its back in the bed at night, with the lantern lit in the corner." loading="lazy" /><figcaption>Asleep at night, on the day replay.</figcaption></figure>

The creature can also make more of them at a [workbench](/recipes#workbench): a [table](/recipes#table), a [bed](/recipes#bed) with cloth and reeds, a [door](/recipes#door) with iron hinges, a [window](/recipes#window) and a [lantern](/recipes#lantern) around a candle.

## Moving the furniture

`pick_up` puts a placed object back in the pack. It takes three seconds and needs room for the item. Once the object is gone, the ground under it can be dug. Then the object can be placed again, there or somewhere else. [What stops a pick-up](/actions#choosing-a-tool-or-a-site)

## Ladders

Two planks and a rope make four [ladders](/recipes#ladder), by hand. Each ladder covers one block of height. It needs a solid block behind it, and a solid block or another ladder below it.

**A ladder is a place to stand.** The creature can stop at any rung with room for its body, then dig, build or place the next ladder above itself. The block behind a ladder cannot be dug while the ladder hangs there.

<div class="pair">
  <figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/animations/climb.png" alt="The creature climbs a line of ladders up the watchtower's stone wall." loading="lazy" /><figcaption>Tick 38,885. It climbs the watchtower on ladders it placed itself.</figcaption></figure>
  <figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/animations/ladder-work.png" alt="The creature holds a ladder with one paw and digs at the edge of the cottage roof." loading="lazy" /><figcaption>Tick 40,905. It takes a tile out of the roof's edge, holding on with one paw.</figcaption></figure>
</div>

## Ruins you can take apart

The ruined walls, the arch, the altar and the watchtower are blocks of [cut stone](/materials#cut-stone), [stone wall](/materials#stone-wall) and [cobble](/materials#cobble). The large boulders and the sea stacks are plain stone. The creature can dig all of them.

The watchtower stands on a plateau with cliffs all round. No path leads up, so the creature needs ladders to reach it.

## Finding it indoors

A house hides the creature that is inside. Follow it, or zoom in close, and the house opens: its roof and the walls between you and the room fade away, and what you see stays lit as the house leaves it. Zoom out and it closes again. The button **Look inside** under Tools turns that off. The door is open only while the creature goes through.

<figure><img src="../superpowers/evidence/2026-12-21-plan6/captures/animations/sleep-day.png" alt="Inside the cottage: the creature lies on its back in the bed under a window, with the lantern lit beside it." loading="lazy" /><figcaption>Tick 30,000 of the home trip, zoomed all the way in from the door side.</figcaption></figure>

The creature's movements are the viewer's drawing. The server says that it sleeps in this bed; the viewer lays it down.

## Replay the trip

One [recorded trip](/lab#a-trip-from-the-cottage) does all of this in 92 commands. It begins with an hour of sleep and ends with a mended roof. The [trip record](/source/docs/superpowers/evidence/2026-12-21-plan6/home.md.txt) lists every step and how it was checked, and [ADR 0025](/source/docs/adr/0025-buildings-ladders-pick-up.md.txt) has the rules.

<!-- sources:worlds/island/manifest.json internal/world/ladder.go internal/world/pick_up.go cmd/worldlab/home.go docs/superpowers/evidence/2026-12-21-plan6/home.md -->
