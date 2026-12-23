# Creature foundations — a world with hooks, and minds outside it

**Date:** 23 December 2026 · **Status:** every question is
settled with Jérôme; the whole waits for a check against the code and for his
approval. Nothing here is built, and nothing is built before he approves it.

## Goal

The world runs whether or not anyone lives in it. A creature's mind is a
program of its own. It plugs into the world through a few hooks, sees what its
creature can see, hears what happened to it and asks it to act.

**There is one creature,** with its own mind, its own thoughts and its own
actions. This phase builds the door and the core of that one mind behind it. What
the creature then does with its days comes next.

## Settled

| # | Decision | In Jérôme's words |
| - | - | - |
| C1 | The first milestone is the mind's foundations, before a day of its own and before a first project. | "The mind's foundations first" |
| C2 | The mind is a separate program in Go. The world offers hooks to see, to interact and to do things. | "separate from the world. So if there is no creator, the world is fine. If there is 100 creators, the world is also fine." |
| C3 | While no mind is connected, the body finishes what it is doing and dozes where it is until its mind returns. | "Doze where it is" |
| C4 | Jérôme places each creature himself: where it starts and what it carries. | "I place each one" |
| C5 | There is one creature. More may come later, by a later decision, and nothing is built for them now. | "We still start with only one creator [...] maybe later we will decide to add more, but that's not the point yet." |
| C6 | When it first wakes it knows its body only: how to walk, take, eat, dig and build, and the names of what it sees. It knows nothing about this island. | "Its body only" |
| C7 | Chance decides its character. A few basic leanings are drawn once, when it first wakes, and stay for life. | "Chance" |
| C8 | It forgets like a person. What mattered stays, ordinary days fade into what they taught it, and what it has not seen for a while grows uncertain. | "Forget like a person" |
| C9 | Small thoughts run on GPT-6.1 Terra. Deep ones stay on GPT-6.2 Sol, as chosen before. | "Terra 6.1" |
| C10 | Jérôme can see everything in its mind but its character, which he learns by watching. | "All but its character" |
| C11 | The phase ends with one island day on the real models, spending at most $3. | "Yes, one day" |
| C12 | Its intelligence has five layers, and the decision API is one of them. | "Don't forget that we have the intelligence in like 4 or 5 layers, including the decision API." |
| C13 | In this phase it learns both rules of thumb and skills. | "Skills too" |

Earlier decisions still hold: creating comes before surviving, no permanent
death, a language model is a tool and not the creature, visitors never command
it, and model spending stops at $90 of the $100 monthly credit
([cognitive design](<../../brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md>),
[architecture](../../architecture.md#direction-creative-first-agreed-2026-12-09)).

## Body and mind

| The body belongs to the world | The mind belongs to itself |
| - | - |
| Where it is, what it carries, how it feels | What it remembers and believes |
| What it can see and reach | What it wants and plans |
| What it is doing now, and whether that worked | How it decides, and when it asks a model |
| Whether it dozes | Its character, its name for itself, its journal |

The world never asks a mind for anything and never waits for one. A mind never
reads the world except through its own creature.

## The hooks

| Hook | What it does | Today |
| - | - | - |
| **See** | What this creature can see now | Works inside the runtime (`Runtime.Observe`). No way in from outside |
| **Hear back** | What happened to this creature, in order, each with its number | The world log has every event. Nothing picks out one creature's |
| **Act** | Ask to do one thing. The world checks it, may refuse it, and says how it ended | Works inside the runtime (`Runtime.SubmitAction`). No way in from outside |

Around them:

- **A key.** The creature's mind proves it is the one with a key. No one else
  can see through the creature or move it.
- **Contracts first.** The hooks are generated contracts like every other
  message, so any program that speaks them can be a mind.
- **Limits.** One action at a time, and a bounded number of looks a second. A
  greedy or broken mind cannot slow the world.
- **Connecting is part of history.** The world records when a mind connects and
  leaves, as it records commands, because dozing changes the world and a replay
  must doze too. Replay knows three kinds of input today; this is a fourth.

### Dozing

When a mind has been gone for a few seconds and its creature's action has
ended, the body dozes. A short hiccup does not put it to sleep. When its mind
returns it wakes, and hears from when until when it dozed. Once bodies tire and
hunger, dozing makes nothing worse.

### Where it starts

Jérôme decides where the creature starts and what it carries. The island's
opening already says both, and that is enough for one: the creature on the yard
today, with three berries and two carrot seeds. No tool for placing more is
built.

### Room for more, at no cost

Every hook names the creature it is for, as the world's actions already do. That
is all this phase does for a second creature.

## What it knows when it first wakes

Its body, and nothing else. It is not told where water is, what is good to eat,
where its home is or that a kiln exists. Whatever it knows later, it found out.

The view it gets today was checked against this on the installed island, at the
creature's first moment. It shows only what is within 18 m and in sight. It
marks nothing as home and names no place it has not seen. Recipes appear only
when it holds what they need, which is how it is meant to learn them.

Proposed, and told to Jérôme on 23 December. To confirm with the whole design:

- **What is edible is no longer given away.** Today "eat" is offered only when it
  holds or can reach something edible, so it knows before it tastes. It should
  be able to try anything it holds or reaches, and learn from what happens.
  This changes the world's rules for eating, so it needs a fresh store.
- **A model's own knowledge counts as a guess.** A language model already knows
  that berries can be eaten and what a kiln is for. No door can hide that. So
  the mind keeps two things apart: what it has lived, and what it supposes. An
  idea from a model starts as a guess, and becomes knowledge only when the
  creature has tried it.

## Its character

The mind draws a few leanings when it first wakes and saves them with
everything else it is. They never change. Its tastes, habits and interests are
not drawn: those come from what it lives through.

- **Within limits.** The draw keeps it curious enough to explore. No draw gives
  a creature that sits still for life.
- **Only leanings that show.** One is added only if it changes something that can
  be seen in what the creature does. Proposed to begin with: how curious, how
  careful, how patient and how playful it is.
- **Repeatable in the lab.** The draw comes from a seed that is saved, so World
  Lab can live the same life again, or the same start with another character.

Jérôme does not see the leanings (C10). They stay in the mind's own save, and can
be opened if a test or a fault needs them.

## What it remembers

- **Moments that mattered stay:** a first discovery, a failure, something it made.
- **Ordinary ones fade while it sleeps.** What they taught it stays, such as "the
  pond is a short walk from the cottage", with a note of what it rests on.
- **What it has not seen for a while grows uncertain.** So it can be wrong, and
  walk back to a bush that has since been picked clean.
- **Some things never fade:** its name, its character, and what it is in the
  middle of doing.

The world already keeps every event for good
([ADR 0008](../../adr/0008-persistence-and-migrations.md)). The mind also keeps
a record of what it thought, chose and forgot. Both are for Jérôme and for
tests. The creature has no way to look anything up in them.

## Five layers of intelligence

From the [cognitive design](<../../brainstorming/Symbios Cognitive Architecture and Emergent Intelligence.md>).
The language model is a tool the creature can use, and the lower a layer, the
more often it is used.

| Layer | What it is | What it does | Runs on | Cost each, about |
| - | - | - | - | -: |
| 0 | Built-in rules | Walking a known way, resting, carrying on with what it was doing | Its own code | nothing |
| 1 | What it has learned | Rules of thumb it worked out itself and has tested | Its own code | nothing |
| 2 | Quick judgements | Yes or no, one of these, or how much: "Is this new to me? Does it matter to what I am doing? Do I know enough? Is a bigger thought worth it?" | OpenAI's Decisions API, `gpt-6-luna` | $0.0005 |
| 3 | Small thoughts | What is this? What could I try? What did today teach me? | `gpt-6.1-terra`, low effort | $0.009 |
| 4 | Deep thoughts | A hard failure, an invention, a plan over days | `gpt-6.2-sol`, high effort | $0.09 |

- **The lowest layer that can handle it does.** It goes up a layer when the one
  below fails or is not sure. The choice is made by plain rules in the mind that
  no model and nothing it learns can rewrite.
- **It moves down with experience.** What took a small thought the first time
  becomes a learned rule once it has held up. That is how it needs the models
  less as it grows.
- **When nothing meaningful changed, nothing is paid for.**
- **With no network or no money, layers 0 and 1 carry on.**

### What it learns by itself

Layer 1 holds two kinds of things. Both are data in a fixed, simple form and
never program code, and a newborn creature has neither.

**Rules of thumb,** such as "a picked bush has berries again after some days". A
rule says when it applies and what to expect or try. It starts as a guess, counts
how often it was right, is trusted only after it has held up, and is dropped when
it stops being right.

**Skills,** a series of steps that gets something done, such as making a knife:
fetch a stone, fetch a twig, put them together. A skill has:

- what must be true before it starts;
- blanks to fill in each time, such as which place and which material;
- its steps, each one an action the world already knows, with a limit on how many;
- how it can tell that it worked;
- what to do when a step fails, and when to give up;
- its record: how often it worked, how often not, and where.

Where a skill comes from: the creature managed something, by trying or with an
idea from a model, and managed it again. Then it keeps the steps that mattered.
A series suggested by a model is only an idea until the creature has done it.

Limits in this phase: a skill cannot call another skill, the world checks every
step like any other action, and a skill that keeps failing goes back to being an
idea.

This phase has no projects, so what gives skills a purpose is curiosity: it wants
to try what it has not done, and to do again what worked. That is enough to learn
by, and no more than that.

### Quick judgements

The [Decisions API](https://developers.openai.com/api/docs/guides/decisions) is
generally available and in the official Go library. One request holds the
evidence and up to 400 questions, and each answer is a probability, a choice from
a fixed list or a score. It writes no text and charges nothing for its answers.
OpenAI says it is about ten times faster than an ordinary call; that is not
measured here.

- Questions about the same moment go together in one request.
- A probability is the model's estimate and not a fact. The limits that turn one
  into a yes are set from recorded examples of our own.
- It decides nothing alone. It advises the rules that choose what happens, and the
  world still checks every action.
- It sits behind a small interface of ours, so another provider, such as Jev, can
  take its place. None is built now.

### What the money allows

$90 a month is about $3 a day of ours, which is two days on the island. Prices
are from [OpenAI's page](https://developers.openai.com/api/docs/pricing) on
23 December 2026. The size of a thought is an estimate, not a measurement:
today's view of the world and some memories, about 6,600 tokens in for layers 3
and 4 and 5,500 for layer 2, with 1,000 out for a small thought and 8,000 for a
deep one.

An island day has room for about 5 deep thoughts, 90 small ones and 400 requests
for quick judgements. The models are settings, so World Lab can compare others
later.

Proposed, and told to Jérôme on 23 December. To confirm with the whole design:

- **The mind makes the call itself, in Go.** ADR 0001 kept model calls in
  TypeScript because Go had no official library. It has one now
  ([openai-go](https://github.com/openai/openai-go)), with the same Responses
  API. The mind is then one program, and `apps/mind` goes once its tests' cases
  are covered in Go.
- **The spending ledger moves with it.** The ledger is Go already. It reserves the
  worst case before each call and refuses what does not fit. What a quiet day
  does not spend is kept for later days in the same month.

## What Jérôme can see

A panel in the viewer, for reading only:

- what it is doing and why, in a sentence it writes for the record;
- what it remembers, and apart from that what it only supposes;
- its journal, once it writes one;
- what it has spent today and this month;
- whether it is awake, thinking, or dozing because its mind is away.

It does not show its character. It says that the character is sealed, so that a
missing line is not taken for a fault. The mind serves the panel itself, because
the world does not know any of this. Like the viewer, it stays on the home network
([ADR 0009](../../adr/0009-security-baseline.md)). The reasons are short notes and
not a model's full reasoning, which the provider does not show.

## Keeping memory and world in step

The world numbers its events and tells no one about an event before it is
saved. A mind saves, with its memories, the number of the last event it took in.
After a crash on either side it asks for everything since that number. So it can
be behind for a moment, and it can never remember something that did not happen.

An action carries an ID the mind chose. If a mind is not sure whether a request
arrived, it sends it again, and the world does it once.

## Lab

World Lab uses the same hooks without the network, in one process, faster than
real time. A mind that decides by its own rules lives the same life again from
the same start. Answers from a model are recorded and played back.

## The world has room

One creature is the plan. This only shows that the choice of hooks does not stand
in the way of more. Measured on 23 December 2026 on an Apple M2 Pro: creatures on
the installed island for five simulated minutes, each walking to places within
12 m and looking around every two seconds. A step has 100 ms.

| Creatures | Step, median | 95% | Slowest | One look, median |
| -: | -: | -: | -: | -: |
| 1 | 0.01 ms | 0.04 ms | 25 ms | 0.39 ms |
| 10 | 0.10 ms | 0.29 ms | 26 ms | 0.41 ms |
| 100 | 1.65 ms | 4.1 ms | 27 ms | 0.47 ms |

It does not cover saving, the network, other actions or thinking. The test was
a scratch file.

Today's separate TypeScript mind answers a request in about 1 ms with its rules
alone. Speed did not decide between languages.

## What changes in earlier decisions

- [ADR 0001](../../adr/0001-topology-and-language-split.md) and
  [ADR 0006](../../adr/0006-cognition-boundary-openai-adapter.md): the runtime
  calls a TypeScript mind and holds the creature's goals and memories. Now the
  mind calls the world, in Go, and holds them itself.
- ADR 0006 names Terra 6.2 for small thoughts. OpenAI does not list it, so they
  run on `gpt-6.1-terra` (C9).
- `DecisionRequest`, `DecisionResult` and the goal, memory and journal records
  leave the world's contracts.
- The command issuers `reflex` and `rule_fallback` go: the world has no thinking
  part.

## What proves the foundations are done

In this phase the creature does little: it wakes, looks around, walks to things
it does not know, tries them, makes what it can, does again what worked,
remembers, and sleeps. That is enough to test each part.

1. **The world needs no mind.** With none connected, everything but the dozing
   body runs exactly as before. Both recorded trips keep every event; a script
   that gives commands counts as a mind, so its creature does not doze.
2. **One key, one creature.** Without the right key, a program can neither see
   through the creature nor move it.
3. **A mind that dies loses nothing.** Stopped at any moment, it comes back with
   its memories, hears what it missed, and remembers nothing that did not happen.
   The same holds when the world is the one that stops.
4. **The body dozes and wakes** as C3 says, and a replay dozes at the same ticks.
5. **The same start gives the same life.** World Lab lives several island days
   twice, with model answers played back, and both runs are identical.
6. **It learns only by living.** Nothing it has not seen or tried is ever marked
   as known, and a model's idea stays a guess until it is tried.
7. **It forgets in bounds.** After many island days its memory has stopped
   growing, and the moments that mattered are still there.
8. **Character shows.** Across many starts, a curious draw and a careful draw
   behave measurably differently.
9. **Money cannot run away.** With made-up prices and failing calls, spending
   never passes the limit, and the creature lives on by its own rules.
10. **The panel tells the truth.** What it shows matches the mind's save, and the
    character is not in anything it sends. For each choice it names the layer.
11. **Every layer does its share.** With recorded answers, each of the five handles
    what it is for. With layers 2 to 4 cut off, the creature lives on. Something
    that took a model the first time is later handled by a rule it learned, with
    fewer paid calls, and in a case the rule was not made from.
12. **A skill is really learned.** A creature that managed something with help does
    it again without a paid call, from another place and with other pieces. When
    something it relies on is moved or missing, it copes or gives up, and does not
    try forever. A creature that never managed it does not have the skill.

No test and no CI run calls a real model.

### The trial

When these checks pass, the creature lives one island day, 12 hours of ours, on
the real models. The limit is $3, enforced by the ledger like any other limit.
Jérôme puts his key in the settings himself and confirms the prices, as the
project requires of a person. The trial answers three questions: what a
judgement, a small thought and a deep one really cost, how often it asked and
why, and whether its ideas made sense. The numbers go back into the table above,
and he sees them before the next phase is designed.

## Not in this phase

Hunger and tiredness that change, a day of its own, projects, drawing and
writing, skills built from other skills, creatures that talk to each other, visitors.
