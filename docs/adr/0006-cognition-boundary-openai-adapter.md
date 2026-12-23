# ADR 0006: How the mind asks a language model

**Status:** Accepted (Wave 0A), rewritten on 23 December 2026 with [ADR 0028](0028-a-mind-outside-the-world.md). The TypeScript worker it first described is gone. **Code:** `internal/mind/think.go`, `internal/mind/models`. **Tests:** `internal/mind/think_test.go`, `internal/mind/models`, `internal/mind/live`. No test calls a real model.

## Context

The creature lives by its own rules and by what it learned. A language model is a tool it can use. A model can be slow, wrong, refuse or be out of reach, and it costs money.

## Decision

**The mind asks and lives on.**

- The core of the mind is a pure function of what reaches it. A question goes out with what it wants from the world. The answer is one more input, some seconds or minutes later, or never. The journal keeps it like any other, so a life with models can be lived again exactly and unpaid.
- It asks one thing at a time. After ten minutes of its time it no longer waits, and a later answer counts for nothing.
- A question that may have been paid for and got no answer, after a crash or a timeout, counts as asked. What it was about is not asked again under another name. If nothing was spent, it may ask again later.

**Plain rules decide when, and which layer.** No model and nothing learned can change them.

| Occasion | First asked | Then |
| - | - | - |
| Things in its hands or within five metres that it knows nothing of, at most every 20 seconds | Judgement: is each good to eat? It holds off its bite for up to five seconds | A small thought once five are still unsure, at most every two hours |
| Skills that failed three times in a row, all in one question, at most once a day | Judgement: how much thought is it worth? | Small or deep, as judged |
| A quiet moment, once a day, if it came by new things | Judgement: how much thought is it worth? | Small or deep, as judged |
| It goes to sleep on a day with something in it | Small thought | — |

- A small thought about something that fails, or in a quiet moment, that leads nowhere is followed by a deep one.
- A layer that gives no answer is left alone, from five minutes to most of a day, doubling each time. It never goes up a layer because the one below is broken, only because it is unsure.
- An island day has at most 400 judgements, 90 small and 5 deep thoughts. That is a guard against a fault that asks without end; a usual day has about ten questions. What they cost is in the [ledger](0007-credit-aware-usage-ledger.md).

**What a model says is a hunch.** It can take four forms: a kind is food, it is not, an item can be taken from a kind, or something comes of several of one item or of some items together. A hunch may name only what the question named. It is kept apart from kinds, rules and skills, tips a choice, and ends when the creature has tried it. Then only the world's answer counts. A bite that never happened, because the request came too late or was withdrawn, settles nothing.

**A question describes.** Each kind comes with what sort of thing it is and what the creature has seen growing on it. Nothing else is told: no recipe, no map, nothing it has not seen.

**The question never holds the character.** So no model can give it away.

**One file knows the library,** `internal/mind/models/openai.go`, behind two small interfaces, `Judger` and `Writer`. Its settings are fixed:

- OpenAI's own address, and only the key it is given: what the shell has set for other tools (`OPENAI_BASE_URL`, an organization, extra headers) does not count;
- no retries by the library: each request is reserved and paid for on its own;
- `store: false`, the default service tier, strict output in the form of the contract `ThoughtDraft`;
- judgements go to the Decisions API, thoughts to the Responses API;
- a provider's error text and the library's own are not passed on, since they can hold parts of a question.

| Layer | Default model | Effort | Most tokens in and out | Time |
| - | - | - | -: | -: |
| 2, judgement | `gpt-6-luna` | — | 200,000 · 4,096 (not charged) | 30 s |
| 3, small thought | `gpt-6.1-terra` | low | 40,000 · 4,000 | 2 min |
| 4, deep thought | `gpt-6.2-sol` | high | 40,000 · 16,000 | 8 min |

`SYMBIOS_QUICK_MODEL`, `SYMBIOS_SMALL_MODEL`, `SYMBIOS_DEEP_MODEL` and the two `_EFFORT` settings replace them.

**The answer is checked** against `ThoughtDraft`, cut to 400 letters and made printable. Text from the world goes to the model as data and never as instructions.

## Consequences

- With no key, no money or no network the creature lives by layers 0 and 1.
- The limits from which a likelihood counts as a yes (0.8) or a no (0.2) are a first guess. They are to be set from recorded answers of our own.
- `go run ./cmd/worldlab questions` collects typical questions, and `go run ./cmd/mind -ask` puts them to the real models and prints what each cost.

## Alternatives

- **Wait for the answer before acting.** The creature would stand still for minutes.
- **Let a model choose the action.** Every step would cost money, and the creature would learn nothing.
- **Free text into memory.** It could not be checked, tried or unlearned.
