# The model leads: what was run

23 December 2026, Apple M2 Pro, branch `creature-foundations`. The proofs use made-up
models. The rehearsals and the live creature asked the real ones.

![The live creature in the new viewer, two minutes into its life](s9-live.png)

## Proof 14: the hands can do everything the world offers

`TestItsHandsCanDoIt`, four creatures on the real island. A made-up model wants one thing
after the other, and the hands have to bring it about. All four reach all 28:

plant a seed, draw water, water the seed, eat, drink, take from a plant, look, follow an
animal, rest · fell a tree, make planks, dig stone, make twigs · a knife, a workbench,
set it down, a spade · a stool, set it down, sit on it, pick it up · dig clay, a kiln,
set it down, wet clay, load the kiln, wait, take out the brick · build a shelter of 60
blocks with a doorway and a roof.

- It takes them about half an hour of the world's time, from three berries and two seeds.
- The shelter is compared with its drawing in the world's own record of changed blocks:
  every block is there and nothing stands in the room.

## Proof 15: its thoughts lead

`TestItsThoughtsLead`, three creatures, three times an hour and a half by day.

- With thoughts, 92 to 94 % of the time goes to what they wanted.
- In the second part no model answers. The creature does some 800 to 1,250 things by its
  own rules, looks for a thought at most 9 times, and keeps its project.
- When thoughts come again it acts on them again, within half an hour.

## Rehearsals with the real models

Three lives in the lab, each with its own character, 102 small thoughts and 111 judgements
for $0.30.

| | Tokens in | From the cache | Tokens out | Cost each | Seconds |
| - | -: | -: | -: | -: | -: |
| Small thought | 3,661 | 2,470 | 252 | $0.0029 | 4.6 |
| Judgement | 536 | 0 | 0 | $0.00005 | 0.3 |

The live creature had 21 small thoughts in its first 27 minutes, for 5.4 cents. An island day
of twelve hours has some six hours of light, so that would be about $1.45 a real day, and
the reviewer measured up to $4.30 for one that wants short things. It now has 36 thoughts
an hour at most, over time, and plans further ahead with each: about $1.30 a real day, or
$40 a month of the $50 that the key allows.

Two of them, in their own words:

> *Pip.* Clay makes me think of a little border for the carrots. I like the thought of
> giving them a fancy patch. — Three tiles should make the patch look important. I hope
> the rabbit notices. — **"Keep your paws off the carrots, rabbit."**

> *Mina.* The pieces won't join in my hands, but they might still look good side by side.
> I want to see those warm colors against the snow. — I don't want to leave the pattern
> with a gap. The rain can wait until I've seen it finished. — **"There, no gap now."**

Nobody asked for a border or a pattern.

## Found on the way

- **A break-off that came too late** was held against the next action. The mind left
  planks alone for minutes because a walk had just ended by itself. And when the next
  action was refused, the mind took the walk it had left for over while the body still
  walked. The live creature had this since the morning.
- **Walled in.** It climbed its own wall as that grew and could not get down, and it built
  on slopes with a door that led nowhere. It now paces out the ground first, clears what
  grows there, never stands on a wall, lays the roof from the walls inwards, and breaks
  out if it is stuck all the same.
- **"Nothing came of it"** was said when it had only lacked one of the things. It now
  hears what was missing.
- **A wish that cannot even begin** led to the next thought at once, and that to the next.
  After two in a row its rules take over for a minute and a half.
- **News that came while it was thinking** was lost. It now belongs to the next thought.
- It saw "landmark" for a shipwreck and a signpost alike. The world now says what such a
  thing looks like.

## A second review

A reviewer who had not seen the reasoning read the step, ran 15 lives with nonsense for
thoughts, and reproduced eleven defects. All are fixed, each with a test that failed first
(`internal/mind/nonsense_test.go`).

1. **A step to eat what it had sown** ended the mind, and ended it again at every start.
2. **A closed wall** round itself was a prison for good. It now ends its pacing outside,
   knows every block it ever laid, and breaks out within a minute.
3. A changed drawing moved the building somewhere else.
4. An idea tried at a kiln that was busy counted as wrong. It now waits for the kiln.
5. A cloud of planks "stood as it was drawn" with nothing laid.
6. It dug sand out of its own finished wall of sand.
7. Two faults in one drawing were reported in random order, so the same inputs could
   give two minds.
8. What it lacked was kept outside the save, so a restarted mind said something else.
9. After a refusal it could forget that its body was still busy.
10. A leaning could reach the panel in a name, a title or the model's own words.
11. Long texts in letters of several bytes silenced it for good.
12. The night counted for how long a step took.

Fixing these turned up three more: it accepted building sites with a sunken path in them,
it called a thing gone that a ledge hid from it, and it set out for the sea hundreds of
times to draw water that cannot be drawn there.
