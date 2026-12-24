# Creature foundations: execution plan

**Date:** 23 December 2026 · **Design:**
[Creature foundations](../specs/2026-12-23-creature-foundations-design.md), approved
by Jérôme on 23 December · **Decision:** [ADR 0028](../../adr/0028-a-mind-outside-the-world.md) ·
**Branch:** `creature-foundations`, cut from `main` at `860c46e`, merged on
24 December at Jérôme's word

**Goal.** One creature with a mind of its own, outside the world: it wakes, looks
around, tries what it does not know, learns from it, remembers and sleeps. World
and mind can each stop at any moment without harm to the other.

**How it runs.** One executor builds the steps in order on this branch and pushes
each one. Nothing merges into `main` before Jérôme says so; S1 to S10 did on
24 December. No step calls a real
model. Step 10 does, once, with his key and his limit.

## Decisions, each open to a veto

| # | Decision | Why |
| - | - | - |
| D1 | A body dozes 5 seconds of the world's time after its mind left, once its action has ended. | "A few seconds" in the design. Long enough for a reconnect, short enough to see. |
| D2 | `dozingSince` is on the body, the tick it dozed off. It is absent while awake. | The mind hears from when until when it dozed, the viewer needs one field, and a scripted world's records stay byte for byte the same. |
| D3 | A world is opened either with the door or for a script. It is fixed when the world begins and saved with it. | The trips and the lab must not doze, and that must not need an event. |
| D4 | A new kernel system, `minds`, runs after the animals and before the actions. | A law of its own, with its own version. Dozing starts on a tick a replay finds again. |
| D5 | A dozing or absent mind's body takes no new action. | Only the mind acts, and it connects first. |

## Steps

Each step ends with its tests, `make test`, both recorded trips where the world's
laws changed, and a push.

- [x] **S1 The body without a mind.** Presence as an input of the world, the
  `minds` law, dozing in the contracts, saves and replay. The viewer shows it.
  *Proofs 1 and 4.*
- [x] **S2 The door.** Connect, see, hear back and act over HTTP, with a key, a
  limit on requests, the world's beginning and the saved mark on each look. A small
  Go client, and a trial mind of a few lines that walks about.
  *Proof 2, and the world's half of 3.*
- [x] **S3 Tasting.** The body answers a try to eat or drink. The view stops
  marking what is edible. Wild plants can be tried. Actions law 11.
  *The world's half of proof 6.*
- [x] **S4 The mind's core.** `cmd/mind` and `internal/mind`: a pure core that
  takes recorded inputs and gives requests, its own store, intentions saved before
  they are asked for, built-in rules (layer 0), curiosity and the drawn character.
  World Lab gets a way in for a mind that decides as it goes.
  *Proofs 3, 5 and 8.*
- [x] **S5 Memory.** Places, moments, what they taught, fading while it sleeps, and
  growing uncertain. *Proofs 6 and 7.*
- [x] **S6 Learning.** Rules of thumb, then skills (layer 1). *Proof 12.*
- [x] **S7 Models and money.** The ledger moves to the mind, with a limit for one
  trial. Quick judgements, small and deep thoughts (layers 2 to 4), the choice
  between layers, and made-up providers for tests. `apps/mind` and its contracts
  go. *Proofs 9 and 11.*
- [x] **S8 The panel.** What it does and why, what it remembers and supposes, its
  spending. The character stays sealed. *Proof 10.*
- [x] **S9 The model leads, with many hands.** Asked for by Jérôme on 23 December,
  while S8 was running. See below. *Proofs 14 and 15.*
- [x] **S9b More to create, and letters.** Asked for by Jérôme on 23 December. See
  below. *Proofs 16 and 17.*
- [x] **S9c Quiet time, fishing and warmth.** Asked for by Jérôme on 23 December.
  See below. *Proof 18.*
- [x] **S10 A fresh island.** Moving it on purpose, and it stays itself. All
  proofs in one command, the wiki, a final review. *Proof 13.*
- [x] **S11 The trial.** One island day on the real models: $0.066 of the $3, and a fault that
  no test had seen. [Record](../evidence/2026-12-23-creature/s11-trial.md)

## S9c: quiet time, fishing and warmth

> "It should also have time of inactivities, like rest, take a nap, go fishing??
> (Let's do that !!)" · "Looks like pip is complaining that's it's cold even inside"

- **D20 It stops by itself.** After 18 to 26 busy minutes it takes a break between two
  steps, whatever its thoughts want. How long depends on who it is. A thought can ask
  for one too. What it meant to do waits, and it goes on with that afterwards.
- **D21 Nothing is asked meanwhile.** No thought, no judgement, no drawing. A thought
  that was already on its way is kept for later. The bell of the letter box ends a rest
  and the fishing, and not a nap.
- **D22 It learns where fish live.** It counts what bit in each water. After twelve
  casts for nothing it leaves that one alone.
- **D23 It knows the cold and what helps.** The moment tells it how warm it feels and
  why. When it is cold it rests by a fire, or in the house that it remembers. It
  lights the campfire itself if it has the wood.

18. **It is not always busy.** Left to itself for five hours it is quiet for an eighth
    to not quite half of the time, in more than one way, and no question goes out
    meanwhile. It fishes as long as it meant to, and lights a fire and is warm by it.

## S9b: more to create, and letters

> "I also feel like the current word is too limitating for its creativity." · "I also
> want him to be able to communicate with me" · "for the thinking model, use luna
> instead of terra"

- **D14 Works are data on objects.** Words, pictures, carvings and tunes, as in
  [ADR 0029](../../adr/0029-works-and-letters.md). A thought brings the work itself. The
  hands find an empty sign, set one down or make one. What a model drew carelessly is
  put right: uneven rows, colours that do not exist, notes out of range.
- **D15 It builds on a pile.** Where it cannot reach, it lays blocks under its feet and
  takes them away again. It fills one layer after the other, stands only where the
  finished drawing leaves a way out, and comes down before it does anything else.
  Doors, windows, lights and furniture can be part of a drawing and are set last.
- **D16 A letter is what somebody says.** It goes into the next thought as a quotation.
  The bell makes a thought come soon, and without any model the rules go and look. It
  sends at most two letters without an answer in one island day.
- **D17 Everyday thoughts on Luna.** Asked the same six questions, Luna's thoughts read
  about as well as Terra's and planned as far ahead, for $0.0004 instead of $0.0027.
  It never spoke aloud, so it is now told how long it has been silent. It has 80
  thoughts an hour over time instead of 36.

- **D18 Luna has the ideas, Sol draws them.** A thought says what a picture, a carving or
  a building is to be. When it begins, one longer thought with its own short
  instructions works out the look, for less than a cent.
- **D19 Its hands itch.** A thought is told what lies ready: an empty easel, a letter
  without an answer, a pack full of planks. It may give in or not.

16. **It expresses itself.** Its words, picture, shape, tune and letter come to stand in
    the world as it meant them. It builds a furnished house and a tower of twelve
    layers exactly as drawn, and leaves no scaffold behind.
17. **Letters go both ways.** A visitor's letter survives a crash of the world, rings
    wherever the creature is, is read, and is not taken for an order. A page of another
    site cannot send one.

## S9: the model leads, with many hands

> "I want it to have A LOT of possibilities to do stuff" · "I really want to put an
> accent on the llm, I want it to have thought, to say stuff not just a bunch of ifs"

Until S8 the built-in rules decided and a model was asked about ten times a day. Now
the model has a running train of thought and decides what the creature wants. The
rules become its hands: they find the way, fetch what is missing, put block upon
block and do not get stuck. When no model answers it lives by its rules, as before.

| # | Decision, open to a veto | Why |
| - | - | - |
| D6 | About once a minute while it is awake, and whenever its steps are done or fail, a small thought (Terra) says what goes through its head, now and then something aloud, and eight to twelve steps. | A train of thought needs a rhythm. One request for thought and deed costs half of two. |
| D7 | It works on one project at a time: a title, a reason, steps, and a building if it wants one. It starts, changes, ends and drops it itself. | "Projects of its own" makes many small abilities add up to something. |
| D8 | It draws its buildings itself, layer by layer, as rows of marks. The hands choose the spot, fetch the blocks and lay them. | Free design, not a list of ready houses. |
| D9 | A deep thought (Sol) comes at the end of a day, and when a small one asks for it, eight a day at most. At night it looks back and rewrites what it wants to keep in mind. | The dear model for what lasts. |
| D10 | The decision API says what is food, and whether something it has just noticed is worth breaking off for. | Quick, and almost free. |
| D11 | Its character is told to the model in words, so that it colours how it thinks and speaks. It is told never to describe itself, and a sentence that does is cut. Panel, log and records still hold nothing of it. | A voice without a character is nobody's. Before, no model heard of it at all. |
| D12 | What a model says is still only an idea until the creature has tried it (proof 6). It sees no list of recipes: a recipe shows once it holds the things, as before. | C6 stands. |
| D13 | It does not take apart what it did not build. It is not shown the cottage's planks as something to dig. | Somebody else's house. |

**New deeds:** dig, fell, build, plant, water, set down, pick up, work at a workbench,
loom, mill, kiln and still, collect what is ready, follow and stay with an animal,
explore a direction, rest on a stool.

**Proof 14:** with a made-up model that asks for each deed in turn, every one of them
succeeds on the real island, from felling a tree to brick from its own kiln and a small
building that stands as it was drawn.

**Proof 15:** its thoughts lead. In a life with a made-up model most of what it does by
day comes from its thoughts. When the model stops in the middle of a project, the
creature lives on by its rules and takes the project up again when the model is back.

## S8 as built

The mind writes its panel from what it has saved, in plain sentences, and tells it
through its door once a second. The world's server keeps the last one in memory and
passes it on to readers. No event, no save and no rule of the world knows of it. The
viewer has a card for it (button "Mind", key M).

- **It cannot tell the character, because it never looks at it.** With any other
  character and the same save, the panel is the same to the letter.
- **Names give nothing away.** Its commands and questions carried the seed of its
  birth, from which the character can be worked out. They carry a digest now.
- **A journal** it does not write yet, so the panel has its last thoughts instead.

## S7 as built

The core asks and lives on, and an answer is one more input ([ADR
0006](../../adr/0006-cognition-boundary-openai-adapter.md)). What a model says is a
hunch in one of four forms, kept apart from what was lived. One reservation pays for
one request ([ADR 0007](../../adr/0007-credit-aware-usage-ledger.md)).

- **A third form of rule.** "Blocks are not food", about a whole family. It is what
  carries a lesson over to things it never met.
- **A new thing to do:** bringing things together on a hunch, up to three of each, to
  see what the world makes of them.
- **The question never holds its character,** so that no model can give it away (C10).
- **The world has no admin endpoint any more.** The ledger was the only thing behind it.
- **Postgres tests run here now,** in a throwaway container.
- **The month's limit is the provider's** (Jérôme, 23 December). The ledger keeps the
  record and can hold a limit for one trial.
- **Measured with the real models:** a judgement costs $0.0001, a small thought $0.002
  and a deep one $0.007, about a tenth of the estimates.

## S6 as built

A rule is one of two sayings so far: a kind of thing *gives* an item, and a picked one
*returns* it after a while. A skill is what to have, how many of each, and the recipe
of the last step. Where to get each thing is left open, and it finds that by its rules
and its memory each time. So skills and rules work together, and a skill moves to
another place by itself.

One new built-in verb, make, and one more, setting a made thing down. Which recipes
there are it learns only by holding what they need, as decided (C6).

## S5 as built

Kinds, places and moments forget each in its own way, and sleep does the work. The
mind can now be wrong: it goes back for plums that are gone. It eats what it likes
now and then, because nothing makes it hungry yet, and it goes home for the night.
Lessons are counts, how often it did a thing and how often that went well. S6 makes
rules of them.

## S4 as built

The core (`internal/mind`) takes one input after the other and answers with what
it wants. The journal writes an input down before the mind takes it, so saving,
crash recovery and exact replay are one mechanism. The lab gives the same core the
same messages in one process (`RunLabLife`), at some 15 minutes of life a second.

- **A flaw in the design came out.** A look counts once the world has saved it. But
  after a crash of the world the new run is past the lost ticks before the mind is
  back, and its saved mark vouches for moments that never were. The mind now hears
  from which tick the world went on. A planted bug that survived the first version
  of the crash test led to it.
- **Its store is a directory** for now, as the world has for development. The
  database of its own comes with the ledger in S7.
- **What it knew grew without bound** until S5 made a memory of it.

## S3 as built

A try needs no new event. Food completes the action, and anything else fails with
`not_food` or `not_drink`. So the recorded trips, which only ever ate what was
food, keep every event. The mind's view is made at the door (`Runtime.See`) and
not in the kernel, so the lab's own recordings do not change either.

## S2 as built

One WebSocket is the whole door: while it is open the mind is connected, so
presence needs no lease and no clock of its own. Two things came out of building
it:

- **A mind hears less than the log knows.** A kiln that is done, a tree's exact
  crop and the blocks of an edit name the creature as their cause, but its body
  would not notice them from afar. The door passes on six kinds of event.
- **A second connection takes the place of the first.** After a lost network the
  first one is most likely a dead half, and the body should not doze for it.

The second reviewer ran 609 random lives with 5,925 restarts: the world came back
the same each time, and `savedTick` never promised too much. The door had five
bugs, all fixed: a mind that left its news unread blocked its own looks; a mind
whose place was taken was not told, so two minds took turns for ever; a store
that stalled for five seconds could keep a left body awake; the limit on requests
began anew with each connection; and a mind that asked for a great deal at once
was taken for dead. Also, the doors now close before the event log does.

## S1 in detail

1. **Contracts, 9.6.0.** `CreatureBody.dozingSince`. Events
   `mind_presence_changed` (`connected` or `away`) and `doze_changed` (`dozing`,
   and on waking `since`). Checkpoint 21 with a 19th section, `minds`.
2. **Kernel.** `State.OpenDoor` before tick 1 gives each creature a link.
   `SetMindPresence` changes it, drafts the event, and wakes the body on
   connecting. `MindsAway` marks all as gone at a start of the world. `MindSystem`
   puts the body to sleep. `actionActor` refuses a dozing body.
3. **Runtime.** `Config.Door` for a cold start. `Start` marks minds as gone in the
   commit of `world_started`, and replay does the same at that event. Presence is
   the fourth input of replay. `cmd/runtime` opens the door unless it is given a
   command file.
4. **Viewer.** A dozing creature lies down like a sleeping one, and its card says
   that it dozes.
5. **Tests.** Dozes at exactly the right tick; not while an action runs; not after a
   short gap; wakes on connecting; a restart in every phase gives the same state
   hash as a run without one; a crash with a mind connected dozes afterwards; a
   scripted world has the same event bytes and state hash as before; damaged saves
   are refused.

## Ledger

| Step | State | Evidence |
| - | - | - |
| S1 | done | 722 kernel, 103 runtime, 220 World Lab, 597 contract, 63 mind and 912 web tests. The home trip's 540 events and the workshop trip's 14,759 are byte for byte those of `main`, and both verify with exit 0. Live: dozing at 5.0 s, still dozing after `kill -9`. [Picture](../evidence/2026-12-23-creature/s1-dozing.png) |
| S2 | done | 27 interface tests, the door's also with the race detector. Live: the trial mind woke the creature and strolled; `kill -9` of the mind and then of the world each left the other in order. A second reviewer then found five bugs in the door and two weak spots; each is fixed and has a test |
| S3 | done | 725 kernel, 105 runtime, 220 World Lab and 34 interface tests. Both trips keep every event |
| S4 | done | Proofs 3, 5 and 8 below. [Record](../evidence/2026-12-23-creature/s4-mind.md) |
| S5 | done | Proof 7, and the way home. [Record](../evidence/2026-12-23-creature/s5-memory.md) |
| S6 | done | Proof 12, and rules of thumb. [Record](../evidence/2026-12-23-creature/s6-learning.md) |
| S7 | done | Proofs 9 and 11, and the halves of 6 and 12 that need a model. [Record](../evidence/2026-12-23-creature/s7-thinking.md) |
| S8 | done | Proof 10. [Record](../evidence/2026-12-23-creature/s8-panel.md) |
| S9 | done | Proofs 14 and 15, a second review and the viewer's new look. [Record](../evidence/2026-12-23-creature/s9-thoughts.md) |
| S9b | done | Proofs 16 and 17, and a third review with thirteen findings, all fixed. [Record](../evidence/2026-12-23-creature/s9b-works.md) |
| S9c | done | Proof 18. [Record](../evidence/2026-12-23-creature/s9c-quiet.md) |
| S10 | done | Proof 13, and all proofs in one command. The living creature moved to a fresh island and stayed itself. [Record](../evidence/2026-12-23-creature/s9b-works.md) |
