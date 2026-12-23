# ADR 0006: How the mind asks a language model

**Status:** Accepted (Wave 0A), rewritten on 23 December 2026 with [ADR 0028](0028-a-mind-outside-the-world.md). The TypeScript worker it first described is gone. **Code:** `internal/mind/think.go`, `internal/mind/models`. **Tests:** `internal/mind/think_test.go`, `internal/mind/models`, `internal/mind/live`. No test calls a real model.

## Context

Jérôme wants a creature with a train of thought that says things, "not just a bunch of ifs". So a language model leads it. A model can also be slow, wrong, refuse or be out of reach, and it costs money.

## Decision

**A thought leads, and the hands carry out.** About every two minutes while it is awake a small thought tells what goes through its head, now and then something it says aloud, how it feels, and eight to twelve steps. It starts, changes, finishes and drops its projects itself, draws its buildings, and notes what it wants to keep in mind. `internal/mind/stream.go` tells the moment and takes the answer over. `internal/mind/hands.go` and `building.go` do the steps: they find the way, fetch what is missing and lay the blocks. They have no wish of their own and say plainly when something cannot be done. The next thought hears that.

**The mind asks and lives on.**

- The core of the mind is a pure function of what reaches it. A question goes out with what it wants from the world. The answer is one more input, some seconds later, or never. The journal keeps it like any other, so a life with models can be lived again exactly and unpaid.
- It asks one thing at a time. After five minutes of its time it no longer waits, and a later answer counts for nothing.
- A question that may have been paid for and got no answer counts as asked. What it was about is not asked again under another name.

**Plain rules decide when, and which layer.** No model and nothing learned can change them.

| Occasion | Layer | How often at most |
| - | - | - |
| Its steps are done | Small thought | 20 seconds after the last one, and 80 an hour over time |
| A step failed, or something new is worth a stop | Small thought | 60 seconds |
| It is at the last step | Small thought, so that it can go on without a pause | 45 seconds |
| In the middle of long work | Small thought | 100 seconds |
| Two thoughts in a row wanted what cannot even begin, or nothing at all | Its own rules for a while, then a small thought | 90 seconds |
| A small thought names a question worth a long one | Deep thought | 8 an island day, with the next line |
| It stands before an easel or a stone, or begins to build, and has only the idea | A drawing: Deep thought with little effort, instructions of its own and only what bears on it | 16 an island day |
| It falls asleep on a day with something in it: what was it like, and what does it want to keep in mind | Deep thought | Once a night |
| Things in its hands or within five metres that it knows nothing of | Judgement: is each good to eat? | 20 seconds |
| It is busy and sees something for the first time | Judgement: is it worth a stop? | 60 seconds |

- While it waits for a thought it stands and thinks, up to 25 seconds. Its rules may pass the time and do nothing with its things.
- A layer that gives no answer is left alone, from 45 seconds, or five minutes where there is no model or no money, doubling each time up to half an hour. After three thoughts in a row that never came it asks for nothing else, and lives by its rules. Its project waits.
- An island day has at most 600 judgements, 700 small thoughts, 8 deep ones and 16 drawings. That is a guard against a fault that asks without end. What they cost is in the [ledger](0007-credit-aware-usage-ledger.md).

**What a model wants is a wish, and what it says of the world is a hunch.** A wish is one of 24 deeds, about things the question named, and the world still checks every action. A hunch can take four forms: a kind is food, it is not, an item can be taken from a kind, or something comes of some items together. It is kept apart from kinds, rules and skills, and ends when the creature has tried it. Then only the world's answer counts.

**A question tells a moment** (`Scene`) in plain words: what it carries, sees and remembers, what it can make, what could be made right here, what happened since its last thought, its last thoughts, its project, its works and letters, and what its hands itch to do with what lies ready. No recipe it has not seen, no map, nothing it has not come across. What seldom changes comes first, so that the provider can keep it.

**A thought hears how it feels to be this creature,** in four sentences and never by a name or a number, and is told never to put that into words. A sentence that names a leaning, in one of ten languages, or repeats five words of those four is cut. That catches a slip. In other words any creature can give itself away. A judgement hears nothing of it.

**One file knows the library,** `internal/mind/models/openai.go`, behind two small interfaces, `Judger` and `Writer`. Its settings are fixed:

- OpenAI's own address, and only the key it is given: what the shell has set for other tools (`OPENAI_BASE_URL`, an organization, extra headers) does not count;
- no retries by the library: each request is reserved and paid for on its own;
- `store: false`, the default service tier, strict output in the form of the contract `ThoughtDraft`;
- judgements go to the Decisions API, thoughts to the Responses API;
- a provider's error text and the library's own are not passed on, since they can hold parts of a question.

| Layer | Default model | Effort | Most tokens in and out | Time |
| - | - | - | -: | -: |
| 2, judgement | `gpt-6-luna` | — | 200,000 · 4,096 (not charged) | 30 s |
| 3, small thought | `gpt-6-luna` | low | 40,000 · 4,000 | 2 min |
| 4, deep thought | `gpt-6.2-sol` | high, and low for a drawing | 40,000 · 16,000 | 8 min |

`SYMBIOS_QUICK_MODEL`, `SYMBIOS_SMALL_MODEL`, `SYMBIOS_DEEP_MODEL` and the two `_EFFORT` settings replace them.

**The answer is checked** against `ThoughtDraft`, cut to 480 letters and made printable. Text from the world, a visitor's letter too, goes to the model as data and never as instructions.

## Consequences

- With no key, no money or no network the creature lives by layers 0 and 1, as well as ever and without a word.
- A model's taste shows. Two creatures with different characters think and build differently, and both like the name Pip.
- The limits from which a likelihood counts as a yes (0.8) or a no (0.2) are a first guess. They are to be set from recorded answers of our own.
- `go run ./cmd/worldlab questions` collects typical questions, and `go run ./cmd/mind -ask` puts them to the real models and prints what each cost.

## Alternatives

- **Ask only when the rules are at a loss.** That was the first version: ten questions a day, and a creature that did much and thought nothing.
- **Let a model choose every action.** Every step would cost money and seconds. A wish such as "build" is some two hundred actions.
- **Free text into memory.** It could not be checked, tried or unlearned.
