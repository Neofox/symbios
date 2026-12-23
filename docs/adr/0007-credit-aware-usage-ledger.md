# ADR 0007: The ledger of what thoughts cost

**Status:** Accepted (Wave 0A), revised on 23 December 2026: the ledger moved from the runtime to the mind ([ADR 0028](0028-a-mind-outside-the-world.md)). **Code:** `internal/mind/budget` (policy, prices, ledger, store in memory, conformance suite), `internal/mind/db/spending.go` (Postgres). **Tests:** `internal/mind/budget`, `internal/mind/db`, `internal/mind/models`.

## Context

The operator receives $100 a month of OpenAI API credit. Going over is not authorized. The key in use since 23 December 2026 has a limit of $50 a month at the provider, so the operator's setting is 50. The limit is ours to enforce; the provider does not guarantee it.

## Decision

1. **Reserve before asking.** The ledger sets aside the most a request can cost: every input token at the highest input price, and all the output it may use. Input is bounded by its bytes, since a tokenizer never makes more tokens than bytes. For a judgement the evidence is counted once for each question, because OpenAI does not say that it is charged only once. The request starts only if that fits.
2. **One reservation, one request,** under the question's own name. A name is taken once. There are no retries inside a reservation.
3. **Settle at what it cost,** by the provider's own count, rounded up to a millionth of a dollar.
   - A request the provider turned away (4xx) is given back.
   - A request that nobody can account for, after a timeout, a crash or numbers that cannot be true, stays charged in full.
   - A request that cost *more* than its reservation is charged as it is, and the mind asks nothing more until it is started again: the limits rest on that never happening.
4. **Three limits.**

| Limit | Default | Setting |
| - | - | - |
| The month, open requests included. It stops a tenth before the whole | $90 of $100 | `SYMBIOS_MONTH_USD` |
| The day: what is left of the month, over the days that are left | about $3 | — |
| One trial, however many days and months it touches. It takes the place of the day's limit | none | `SYMBIOS_TRIAL`, `SYMBIOS_TRIAL_USD` |

5. **Nothing is paid for** without a ledger that lasts (the mind's database), nor without prices that a person has confirmed (`verified: true` in `config/pricing.json`). A price that is left out is refused and does not read as free.
6. **Reservations are taken one at a time,** by a lock in the database. So nobody can reserve what another just did, in whatever month.

## Consequences

- With the limit reached the creature lives on by its own rules. What a quiet day does not spend is kept for later days of the month.
- **The ledger lives in the mind's database, so that database is never dropped to start over:** the month would begin again at nothing. A new life takes a new name there (`SYMBIOS_LIFE`), beside the old one and under the same ledger.
- The ledger counts what we know. Reconcile it against the provider's usage page.
- A life kept in a directory instead of the database never asks a model.

## Alternatives

- **Trust the provider's budget alerts.** They warn and do not stop.
- **Count after the fact.** Requests at the same time could pass the limit together.
- **Let a crashed request go free.** It may have been billed.
