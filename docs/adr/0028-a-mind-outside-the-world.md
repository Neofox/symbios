# ADR 0028 — A mind outside the world

Accepted on 23 December 2026. Jérôme settled the fourteen decisions behind it one
by one and approved the design ("Approve it").

[Design](../superpowers/specs/2026-12-23-creature-foundations-design.md) ·
[Plan](../superpowers/plans/2026-12-23-creature-foundations.md)

## Context

The runtime was to call a stateless TypeScript worker for each decision and to
hold the creature's goals and memories itself ([0001](0001-topology-and-language-split.md),
[0006](0006-cognition-boundary-openai-adapter.md)). Nothing in the live world ever
called it. Jérôme wants the reverse: a world that is complete without any
creature, and a mind that is a program of its own.

## Decision

- **The mind calls the world.** It is one Go program. The world never asks it for
  anything and never waits for it.
- **Three hooks,** see, hear back and act, as generated contracts. A key opens
  them for one creature. Requests are limited before they reach the world.
- **Presence is an input of the world.** Connecting and leaving are events, and a
  restart applies them again. A start of the world means that no mind is there. A
  world driven by a script has no such door, and its creatures never doze.
- **A body without a mind dozes,** by a law of the kernel, some seconds after its
  mind left and its action ended.
- **A look says how far the world is saved.** The mind keeps a look as a memory
  only once the world is saved that far. When the world stopped and went on, its
  `world_started` event says from which tick, and what the mind saw after that
  tick never was. The saved mark alone cannot tell it: by the time the mind is
  back, the new run has long passed the lost ticks.
- **The mind is a pure function of what reaches it.** It has no clock and no chance
  of its own. Its program writes each input down before the mind acts on it. So a
  crash loses nothing, and the record of a life can be lived again exactly.
- **A mind is not told what is food.** Any carried item, anything in reach and any
  wild plant may be tried. Food is eaten and the action completes. Anything else
  fails with `not_food` or `not_drink` after the same time, with nothing used up.
  The mind's view leaves out the world's three hints: the `eat` and `drink`
  offers, those affordances, and the names that begin with `food.`
- **The mind owns what it is:** memories, rules, skills, character, the record of
  its life and the ledger of its spending, in a database of its own. It cannot
  read the world's.
- **It shows itself for reading.** Once a second it tells a panel through its door:
  what it does and why, which layer had the idea, what it knows and apart from that
  what it only supposes, and what its thoughts cost. The server keeps the last one in
  memory for readers (`GET …/creatures/{id}/panel`), and the world knows nothing of it.
  The panel is written without a look at the character and says that it is sealed.
- **Five layers of intelligence.** Small and deep thoughts lead: they say what it
  wants. Quick judgements say what is food and what is worth a stop. What it learned
  itself and its built-in rules carry that out, and take over when no thought comes.
  The world checks every action ([ADR 0006](0006-cognition-boundary-openai-adapter.md)).

## What it replaces

| Earlier | Now |
| - | - |
| 0001: a TypeScript mind that Go calls | A Go mind that calls Go. `apps/mind` is gone |
| 0006: `DecisionRequest`, `DecisionResult`, providers | Hooks, and adapters inside the mind. One reservation pays for one request, and the library retries nothing |
| 0007: the runtime reserves money | The mind does, in its own database, with a limit for one whole trial as well |
| 0009: the mind listens and takes a token | The world's hooks take the creature's key. The viewer's server passes the mind's panel on |

Those pages are brought up to date with each step.

## Versions

| Step | Protocol | Checkpoint | Laws |
| - | - | - | - |
| 1, dozing | 9.6.0 | 21, with the section `minds` | minds 1 |
| 3, tasting | the same, not yet released | the same | actions 11 |
| 7, models | the same: the issuers `reflex` and `rule_fallback`, `decisionRequestId`, the status `cognition` and the old mind's records left it | the same | — |

## Consequences

- The world can be run, tested and replayed with no mind at all.
- Two programs save separately. The numbers of events, and the saved mark on each
  look, keep them in step.
- A world's laws change with dozing and tasting, so stores start fresh.

## Alternatives

- **The mind inside the runtime.** Saving both together would be simpler, but a
  fault in the mind could stop the world, and the world would not be complete by
  itself. Jérôme chose against it.
- **Everything in TypeScript.** It would need its own storage and an exact replay
  of its own, next to the Go one the world has.
