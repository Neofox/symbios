# ADR 0007: The ledger of what thoughts cost

**Status:** Accepted (Wave 0A), revised on 23 December 2026: the ledger moved from the runtime to the mind ([ADR 0028](0028-a-mind-outside-the-world.md)). **Code:** `internal/mind/budget` (policy, prices, ledger, store in memory, conformance suite), `internal/mind/db/spending.go` (Postgres). **Tests:** `internal/mind/budget`, `internal/mind/db`, `internal/mind/models`.

## Context

Thoughts cost money at OpenAI. Until 23 December 2026 the ledger held a monthly limit of its own ($90 of $100) and spread it over the days. That day Jérôme set a hard limit of $50 a month on the key and asked for the built-in one to go: "the api have built in limit it will stop when the spending limit as been hit". OpenAI enforces a [hard limit](https://developers.openai.com/api/docs/guides/spend-limits) on a key, a project or an organization with an error, and says that it can be passed slightly because it does not act at once. An *alert* there only sends a message.

## Decision

1. **Reserve before asking.** The ledger sets aside the most a request can cost: every input token at the highest input price, and all the output it may use. Input is bounded by its bytes, since a tokenizer never makes more tokens than bytes. For a judgement the evidence is counted once for each question: the first real one was charged that way. In a trial the request starts only if that fits.
2. **One reservation, one request,** under the question's own name. A name is taken once. There are no retries inside a reservation.
3. **Settle at what it cost,** by the provider's own count, rounded up to a millionth of a dollar.
   - A request the provider turned away (4xx) is given back.
   - A request that nobody can account for, after a timeout, a crash or numbers that cannot be true, stays charged in full.
   - A request that cost *more* than its reservation is charged as it is, and the mind asks nothing more until it is started again: the limits rest on that never happening.
4. **The month's limit is the provider's,** on the operator's key. When it is reached the mind hears `no_money` and lives on by its own rules. It asks again later, at longer and longer intervals.
   **One trial can have a limit here,** with `SYMBIOS_TRIAL` and `SYMBIOS_TRIAL_USD`, however many months it touches. Nothing passes it.
5. **Nothing is paid for** without a ledger that lasts (the mind's database), nor without prices that a person has confirmed (`verified: true` in `config/pricing.json`). A price that is left out is refused and does not read as free.
6. **Reservations are taken one at a time,** by a lock in the database. So nobody can reserve what another just did.

## Consequences

- Without a trial nothing in this program stops the spending. The hard limit on the key has to be there.
- **The ledger lives in the mind's database, so that database is never dropped to start over:** a trial would forget what it spent, and the record of the month would be gone. A new life takes a new name there (`SYMBIOS_LIFE`), beside the old one and under the same ledger.
- The ledger counts what we know. Reconcile it against the provider's usage page.
- A life kept in a directory instead of the database never asks a model.

## Alternatives

- **A monthly limit here as well.** That was the first decision. Jérôme chose the provider's alone.
- **Count after the fact.** Requests at the same time could pass the limit together.
- **Let a crashed request go free.** It may have been billed.
