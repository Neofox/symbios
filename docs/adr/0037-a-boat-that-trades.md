# ADR 0037: A boat that trades

**Status:** Accepted, 25 December 2026.

> "Hey you still have 5hours more to add more stuff to the island ! And increases the complexity
> and amount of stuff pip can do / need to do"

## Context

The island grows and holds far more than one creature needs. It knows how to bake bread, dry fish
and make paper, and nobody asks for any of it. And [the old lighthouse](0036-things-that-want-looking-after.md),
once it shines, should change something.

## Decision

**Now and then a little boat lies on the beach.** On its board stands what it wants and what it gives
for that. Nobody is ever seen in it.

- It lands by daylight on level sand by the sea, 24 m or more from any creature, and stays for one
  island day. It sails when nobody is near, and a while after it has got everything.
- The first visit can start after two hours. After sailing, the boat spends about 18 hours at sea,
  or eight if the lighthouse is complete. It waits for daylight and a clear beach before landing.
  Its stern points towards the sea, within one hull length of the water.
- `put_in` brings it what it wants, in any amounts. It takes no more than that, and nothing else
  (`not_wanted`). With the last thing it gives what it promised, straight into the pack. If there is
  no room for that, it waits (`inventory_full`).
- **What it has got it remembers.** It comes back for the rest. After three visits in vain it asks for
  something else if another order is open, and goes on with the old order when that comes round again.
- Of thirteen orders, eight come once. They bring what the island cannot make: a gramophone, a ship's
  clock, a globe, a paper lantern, a tea set, a kite, a parasol and a rocking horse. The other five
  come again and again, and pay with glass, iron, cloth, old coins or a gemstone.

**The mind** gets the deed `trade`. It is the same as `restore`: its hands get what is wanted, as far as
they know how, and bring it. The board is read like a sign. A boat that it does not see where it was
it forgets.

## Consequences

- Protocol 10.5.0, finds law 3, actions law 19. The checkpoint keeps format 23: the finds have a `boat`
  once one may come.
- World Lab has no finds, so no boat comes there.
- An entity has a `trade` as long as it wants or gives something, and the event `traded` tells of every
  delivery.

## Alternatives

- **A trader one can see and talk to.** That is a second mind, and "not yet".
- **Prices in coins.** Then the creature would collect coins, and not bake bread.
- **Losing what was brought when the boat sails.** Nothing here is lost for being slow.
