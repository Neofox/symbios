# ADR 0034: Chests, finds, books, colours and what the sky shows

**Status:** Accepted, 24 December 2026.

> "Add more recipes? More material? More opportunities to do things?" … "you have carte blanche,
> you know where we are going"

## Context

The creature had 108 kinds of items and 91 recipes, and three things held it back. Its pack was
full most of the time. Everything there was to find it had seen. And it built in brown. The
[design](../superpowers/specs/2026-12-24-more-to-do-design.md) says what was wanted.

## Decision

- **A container is a placed object with an inventory.** `ObjectRule.slots` makes one, and the
  only one is `furniture.chest`, with 24 places. `put_in` and `take_out` move up to 64 of one item
  between it and the pack, within two metres. Both ends are checked first, so nothing is lost in
  between. It takes no raw water. One sees `holds` and `freeSlots` from within three metres, and a chest
  that holds something is not picked up (`not_empty`).
- **Finds** are a list in the manifest: nine small objects, where each can lie, and how often.
  Once a minute the new system `finds` 1 looks whether one is due, on average one an hour. It
  draws a kind and a place from a stream of its own. It never puts one within 24 m of a creature,
  and at most 14 lie about. What nobody has taken after 36 hours, three island days, is gone
  (`washed_away`), again only when nobody is near. What a creature picks up and sets down again is
  its own and stays.
- **A bottle has words in it**, one of thirty letters in the manifest. They are data for a mind to
  read, and no task: the world does not check whether anything is done.
- **A book is a surface for `pages`.** Each `inscribe` adds its pages after those that are there,
  twelve at most and 280 letters each. The title stays until a new one comes.
- **Six dyes and seventeen coloured blocks**: planks, felt and tiles in red, blue, yellow, green,
  black and white. A yellow tile there was. They are blocks like any other, so rain, walls and
  drawings need no new rule.
- **21 more things to make**: chest, chair, shelf, rug, vase, flower pot, flag, scarecrow,
  birdhouse, wind chime, sundial, glass lamp, bell, book, telescope, drum, jam, fish soup,
  pancakes, baked apple and salad. A flag
  bears a picture, and a drum plays a tune.
- **What the sky shows is worked out and never stored** (`Environment.phenomena`): thunder, fog,
  a rainbow, shooting stars and northern lights. It follows from the weather, the sun, and for
  the nights from the seed and the number of the day. It changes nothing.
- **The mind** keeps in memory what it saw in a chest, and its hands fetch things from there. It
  opens a bottle before it takes it along. A thing in the sky is news once. For lights in the
  night sky it gets up, goes out before its door, looks for six minutes, and goes back to bed.

## Consequences

- Protocol 10.2.0, actions law 16, `finds` 1 every 600 ticks after `needs`, checkpoint 23 with 21
  sections. The bundle has 65 block materials, 161 items, 46 objects and 141 recipes.
- With the finds switched off, the island is bit for bit what it was at ticks 0, 3,001, 12,000
  and 51,000. So the climate gates hold.
- Finds have numbers of their own (`ent_find000001`), for a script or a recording names what it
  places by the next free number of the world. World Lab runs the island without finds all the
  same: its audits account for every event.

## Alternatives

- **A bigger pack.** Then nothing would ever stand in a house, and there would be nothing to put
  in order.
- **Finds that are drawn when somebody looks.** Two who look would see two islands.
- **Rewards for what a bottle asks for.** It should do that because it wants to, or not at all.
