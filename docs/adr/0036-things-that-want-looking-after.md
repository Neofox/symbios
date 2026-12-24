# ADR 0036: Things that want looking after, and a lighthouse

**Status:** Accepted, 24 December 2026.

> "Hey you still have 5hours more to add more stuff to the island ! And increases the complexity
> and amount of stuff pip can do / need to do"

## Context

The creature can do a great deal, and has to do nothing. A knife lasts for ever, a pack full of
berries feeds it for weeks, and no work of its own takes longer than an afternoon. What it finds on
the beach is pretty and leads nowhere.

An earlier decision still holds: nothing bad ever happens to it ("Make them real, gently").

## Decision

**Tools wear out.** Each use of a tool that an action is done with counts. A knife lasts 30 uses, an
axe and a rod 40, a spade and a pick 80. The last use still works, and then the tool is gone
(`tool_worn_out`). The body keeps the count (`CreatureBody.wear`), one for each kind of tool.

**Fresh food goes off.** With each new day one part in `keepsDays` of every fresh food in a pack
becomes `material.scraps`, and half as much in a chest (`food_spoiled`). Fish keeps 2 days, berries
4, bread 5, apples 10. What is dried, or was never fresh, keeps for good. While the creature
dozes, because its mind is away, nothing goes off.

**Scraps are good for something.** Four of them, or bark and herbs, make a block of **compost**, the
richest ground there is.

**An old lighthouse can be built up again.** It stands on the headland in the south-east as a stump
with ivy. Four parts follow each other, and each takes what the one before does not:

| Part | Takes |
| - | - |
| The foot | 24 cobble, 3 mortar |
| The tower | 24 cut stone, 4 mortar |
| The lamp room | 24 planks, 6 ladders, 4 ropes |
| The lamp | 12 charcoal, 8 glass, 2 iron ingots |

- `put_in` brings it there, in any amounts and over any number of days. It takes no more than it
  wants, and nothing else (`not_wanted`). Nothing can be taken out again.
- When a part is complete it stands at once (`restoration`), and the tower grows. It stands on the
  same ground from the first part to the last, so no way is ever cut off, and from the start nothing can be put
  where the whole tower will be.
- When all of it stands, it shines by night. And then crates wash ashore, because ships can find the
  island again.

**A map leads somewhere.** Now and then a map lies on the beach with a riddle on it. Seven of them
exist, and each means another place. What it leads to comes to lie there at the same moment as the
map: a treasure box or a sea chest, which is picked up and opened in the hands. Each map is
found once.

**Hens live by the cottage.** Four of them scratch about west of it. Each leaves an egg now and then,
never more than four lie about, and an egg makes a fried egg, an omelette or a cake.

**The mind** gets one new deed, `restore`: its hands get what the next part takes, as far as they know
how, bring it there, and say what is missing. It hears of a worn tool, of food that went off and of
each part that stands. It never forgets the lighthouse, and keeps a map in mind until it has come
upon a box. Its fingers itch for all of it, but nobody tells it to.

## Consequences

- Protocol 10.4.0, animals law 3, needs law 2, finds law 2, actions law 18. The checkpoint keeps
  format 23.
- What lies about is called after the item that it is, no longer after its model.
- World Lab leaves out wear, spoilage, finds and eggs, so its recorded trips stay as they were.
  The lighthouse and the hens stand and live there too.

## Alternatives

- **Rabbits that nibble the garden**, with a fence and a dog against them. A crop takes days to
  ripen, and losing it overnight would be a punishment. There is a fence, for whoever likes one.
- **Tools that can be repaired.** Making a new one is the same work, and one rule less.
- **A lighthouse of single blocks**, drawn and laid like a house. It would be 1,200 of them. The
  creature has its own houses for that.
- **Treasure that must be dug up.** The creature would have to dig up a meadow for one box.
