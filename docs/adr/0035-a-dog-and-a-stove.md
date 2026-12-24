# ADR 0035: A dog that can be won over, and a stove

**Status:** Accepted, 24 December 2026.

> "More creatures: not yet but we can imagine a simpler creature like a dog or something"
>
> "Find things to do for the next 15h you have carte blanche"

## Context

The creature talks to trees and rabbits, and nothing on the island ever answers. A second mind is
not wanted for now. The [idea of a dog](../superpowers/specs/2026-12-24-dog-design.md) left three
questions open. With a free hand for the day they were answered as proposed: it comes by itself,
it is wild at first, and it is a dog.

The same day the creature answered a letter: "You said warmth is coming. What is it, and will it
help keep my little room warm? I'm still cold inside."

## Decision

**The dog is an animal** ([ADR 0027](0027-animals.md)) of a species with `tame` rules. No language
model is asked for it.

- **It comes ashore by itself**, once: `finds.strays` names the species and the beach. It appears
  on the first morning at least one hour after the world has heard of it, 24 m or more from any
  creature. Nobody is told.
- **It remembers one thing: how it was treated.** Trust runs from 0 to 1,000. It grows with food
  (35, at most every twenty minutes), touch (20), play (12) and calm (2 a minute, up to 350), and
  falls by 15 when it is chased, never below a third of the most it ever was.
- **Three stages one can see** (`AnimalBody.trust`). `strange`, below 300: it keeps 11 to 17 m
  away, runs from one who walks up to it, and eats only when nobody stands beside the food.
  `used_to_it`: 5 to 9 m, comes now and then when it is called, lets itself be stroked. `friend`,
  from 650: it follows, lies down beside one who rests, sleeps beside one who sleeps, and brings
  something along every hour and a half or so.
- **It goes where a creature can go**, through doors and shallow water too, but not up ladders. It takes its ways
  from the same navigation as `move_to`.
- **One action, `handle_animal`**, with `call`, `feed`, `stroke`, `throw` and `name`. Any animal can
  be stroked and named, the rest only one that can be tamed understands (`not_tame`). While it is
  strange it is `shy`. What it does comes as the event `animal_deed`.
- **It is safe and harmless.** It breaks nothing, hunts nothing, needs nothing, and nothing happens
  to it. It barks at a rabbit now and then.
- **The mind** is told how an animal behaves, never its number. What helps against shyness it finds
  out. Its own rules never run after a shy dog. It remembers a friend for good.

**The stove** is a station like the campfire, of six cobble and two wet clay. A fire in it
burns eight times longer (`burnsLonger`): 32, 48 or 96 minutes instead of 4, 6 or 12, so it can heat a room while one lives in it. The rules for
warmth are the same: 5 m, and no way through a wall or a shut door.

**Tall things are set down by their foot.** `place` asked that every cell of the thing be within
2 m, so a door, six blocks high, could not be set down from the ground at all, and a scarecrow
only in some places. Now only the base must be in reach. One still has to see every cell.

## Consequences

- Protocol 10.3.0, animals law 2, actions law 17. The checkpoint keeps format 23: an animal that
  can be tamed has a member `tame`, and the finds have `strays` once there are any.
- The sheep and the rabbits live tick for tick as before.
- World Lab has no finds, so no dog comes there.

## Alternatives

- **A dog with a language model.** It would cost as much as the creature, and talk.
- **Hunger for the dog.** Then not caring would be punished. Nothing here is.
- **A friend from the start, or one that Jérôme sends.** Winning it over is the best part.
