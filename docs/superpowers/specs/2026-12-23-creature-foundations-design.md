# Creature foundations — a world with hooks, and minds outside it

**Date:** 23 December 2026 · **Status:** draft, being settled with Jérôme one
question at a time. Nothing here is built, and nothing is built before he
approves the whole.

## Goal

The world runs whether or not anyone lives in it. A creature's mind is a
program of its own. It plugs into the world through a few hooks, sees what its
creature can see, hears what happened to it and asks it to act. With no
creature the world is fine, and with a hundred it is fine too.

This phase builds that door and the core of one mind behind it. What the
creature then does with its days comes next.

## Settled

| # | Decision | In Jérôme's words |
| - | - | - |
| C1 | The first milestone is the mind's foundations, before a day of its own and before a first project. | "The mind's foundations first" |
| C2 | The mind is a separate program in Go. The world offers hooks to see, to interact and to do things. Many creatures can connect, each on its own. | "separate from the world. So if there is no creator, the world is fine. If there is 100 creators, the world is also fine." |
| C3 | While no mind is connected, the body finishes what it is doing and dozes where it is until its mind returns. | "Doze where it is" |
| C4 | Jérôme places each creature himself: where it starts and what it carries. | "I place each one" |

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

- **A key per creature.** A key opens one body. It cannot see through another
  creature or move one.
- **Contracts first.** The hooks are generated contracts like every other
  message, so any program that speaks them can be a mind.
- **Limits.** One action at a time, and a bounded number of looks a second. A
  greedy or broken mind cannot slow the world.
- **Connecting is part of history.** The world records when a mind connects and
  leaves, as it records commands, because dozing changes the world and a replay
  must doze too.

### Dozing

When a mind has been gone for a few seconds and its creature's action has
ended, the body dozes. A short hiccup does not put it to sleep. When its mind
returns it wakes, and hears from when until when it dozed. Once bodies tire and
hunger, dozing makes nothing worse.

### Placing a creature

Jérôme places a body on ground where a creature can stand, chooses what is in
its pack, and gets the key for its mind. Until a mind connects, the body dozes,
like any body without one. The world records the placing in its history.

This is an exception to "nobody plays god"
([architecture](../../architecture.md#direction-creative-first-agreed-2026-12-09)),
and the only one: he decides that a creature exists and how it starts, and from
then on he cannot move it or tell it what to do. What it carries at the start is
the one thing in the live world that does not come from the world, so the pack
stays small.

The creature that stands on the yard today becomes the first one placed.

Proposed, not yet asked: he can also take a creature off the island. Its pack
stays where it stood, and its mind keeps its memories.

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

## What a hundred creatures cost

Measured on 23 December 2026 on an Apple M2 Pro: creatures on the installed
island for five simulated minutes, each walking to places within 12 m and
looking around every two seconds. A step has 100 ms.

| Creatures | Step, median | 95% | Slowest | One look, median |
| -: | -: | -: | -: | -: |
| 1 | 0.01 ms | 0.04 ms | 25 ms | 0.39 ms |
| 10 | 0.10 ms | 0.29 ms | 26 ms | 0.41 ms |
| 100 | 1.65 ms | 4.1 ms | 27 ms | 0.47 ms |

It does not cover saving, the network, other actions or thinking. The test was
a scratch file; the plan turns it into a benchmark.

Today's separate TypeScript mind answers a request in about 1 ms with its rules
alone. Speed did not decide between languages.

## What changes in earlier decisions

- [ADR 0001](../../adr/0001-topology-and-language-split.md) and
  [ADR 0006](../../adr/0006-cognition-boundary-openai-adapter.md): the runtime
  calls a TypeScript mind and holds the creature's goals and memories. Now the
  mind calls the world, in Go, and holds them itself.
- `DecisionRequest`, `DecisionResult` and the goal, memory and journal records
  leave the world's contracts.
- The command issuers `reflex` and `rule_fallback` go: the world has no thinking
  part.

## Open, in the order we take them

1. What a creature knows when it is born, and who decides its character.
2. What a mind remembers and how it forgets.
3. When it may ask a model, who keeps the shared budget, and which program makes
   the call. The working TypeScript adapter is about 600 lines.
4. What Jérôme can look into: its thoughts, its memories, its costs.
5. What proves the foundations are done.

## Not in this phase

Hunger and tiredness that change, a day of its own, projects, drawing and
writing, learning new skills, creatures that talk to each other, visitors.
