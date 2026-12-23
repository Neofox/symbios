# ADR 0029 — Works, height and letters

Built on 23 December 2026, after Jérôme's messages of that day:

> "I also feel like the current word is too limitating for its creativity. I also want
> to make sure that he can be creative as much as possible."
>
> "I also want him to be able to communicate with me, so if he wants something, I can
> look into making it. like a letter box or something?"

[Plan](../superpowers/plans/2026-12-23-creature-foundations.md#s9b-more-to-create-and-letters) ·
[Record](../superpowers/evidence/2026-12-23-creature/s9b-works.md)

## Context

The [direction](../architecture.md#direction-creative-first-agreed-2026-12-09) puts
building, drawing, writing and communication first. The island offered building
only, and no higher than five blocks: that is how far a creature reaches from the
ground. A door is six blocks high, so no house of its own could have one. Nothing it
thought could stay in the world, and nobody outside could answer it.

## Decision

- **A work is data on an object.** A sign bears words (280 characters), an easel a
  picture (24 × 24 cells in 14 pigments), a carving stone a shape (16 × 16 × 16
  cells). `inscribe` puts it there and takes the longer the more there is to it. The
  world checks the form and never the meaning. Taking the object away loses the work,
  because things in a pack are all alike.
- **A tune is an activity.** `play` takes a carried instrument and at most a minute
  of notes. The notes are part of the activity, so every viewer plays the same
  melody from the same tick. It changes nothing.
- **A block under its own feet lifts a creature.** `build_block` into its own feet
  cell raises it by one, if there is room for its head, and digging that block away
  lowers it again. So it climbs as high as it has blocks, without a new action.
- **One letter box connects the creature with its visitors.** `post_letter` puts a
  letter in, and looking into the box takes out up to four that wait. Its bell is
  heard all over the island while a visitor's letter waits.
- **A visitor's letter is an input of the world,** like the presence of a mind. It is
  saved before the visitor hears of it, and a restart delivers it again. It is the
  only thing a visitor can do. It commands nothing: the world only keeps it, and the
  mind is told that it is what somebody says, never an instruction.
- **Who may send one.** `POST /v1/worlds/{id}/letters` takes JSON from the viewer's
  own origin. Pages of other sites are refused, and so is everybody without the admin
  token where one is set. Twenty letters can wait, and then the box is full. Without a
  token the request must also be made to this computer by its own name, or by one that
  its owner has given to the viewer (`SYMBIOS_VIEWER_HOSTS`).

## Consequences

- Protocol 9.7.0, actions law 12 and checkpoint 22 with the new section `letters`.
  Worlds from before need a fresh store. A mind moves there with `mind -move`
  ([0028](0028-a-mind-outside-the-world.md)).
- The opening island has the letter box `ent_letterbox`. It has a name for an ID, so
  the things a creature sets down keep the numbers they had. With the box and the
  animals taken out, the first day of the island is the same as before, bit for bit
  (`TestCheckpoint20Island`).
- Digging away the block under its own feet was refused before. It still is over a
  hollow and on a ladder.
- Works and letters are untrusted text. A viewer shows them as text only.

## Alternatives

- **Pictures made of blocks only.** That works already and stays. It is slow and
  coarse, and it cannot say anything.
- **Free shapes with collision.** A carved shape does not block a path. The stone it
  stands on does. Shapes that one could climb would touch navigation and the save of
  every world, for little.
- **A chat window.** It would put the visitor inside its head at any moment. A letter
  waits until the creature goes and reads it.
