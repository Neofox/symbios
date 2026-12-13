# ADR 0007: Credit-aware usage ledger

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §4 (Scheduler and model safety). **Code:** `internal/budget` (policy, pricing, ledger, memory store, conformance suite), `internal/store/budget.go` (Postgres store), `internal/store/migrations/0001_foundation.sql`.

## Context

The operator receives $100 per month of OpenAI API credit. Paid overage is not authorized. The application cap is ours to enforce; the provider does not guarantee it.

## Decision

### Policy

`budget.DefaultPolicy` sets:

- monthly allowance $100 (100,000,000 µ$);
- stop threshold **$90**, which includes outstanding reservations;
- a $10 buffer for other usage and billing uncertainty;
- reset on day 1 at 00:00 UTC (configurable day, hour and time zone; days past the end of a month clamp to its last day);
- reservation TTL of 2 min;
- daily pacing on: today's allowance = (threshold − charges before today) / days remaining. That gives about $3/day for a 30-day period.

### Pricing

- `config/pricing.json` is operator-owned and gitignored. Prices are in µ$ per one million tokens for input, cached input, cache-write input and output.
- **The ledger refuses every grant unless the table is marked `verified`.** That flag means a human checked the provider's current pricing page.
- The committed `config/pricing.example.json` is synthetic and unverified. A test asserts it refuses grants.
- **Formulas:**
  - Cost = uncached·in + cached·cachedIn + cacheWrite·cacheWriteIn + out·out, rounded up per 1M tokens. Output tokens include reasoning tokens, as reported by the Responses API.
  - Upper bound per attempt = maxIn·max(in, cachedIn, cacheWriteIn) + maxOut·out.

### Flow

1. The runtime (Wave 1D) calls `Reserve(GrantRequest)` before each inference request.
   - The store sums the period's charges and reserves `maxAttempts × upperBound` atomically.
   - It refuses with `ErrPeriodExhausted` above the threshold and `ErrDailyPace` above today's allowance.
   - On refusal the runtime sends no budget, and the mind uses rules.
2. The `BudgetGrant` travels in the `DecisionRequest`, and the mind obeys its caps (ADR 0006).
3. `Settle(reservationId, usage)` prices the reported attempts.
   - An unreported attempt (timeout or transport error) is charged at the per-attempt upper bound until reconciled.
   - A report with zero attempts releases the reservation (charge 0).
   - Settling twice is a no-op.
   - A late report after expiry replaces the conservative charge with the actual cost.
   - Settling a released reservation is an error.
4. `ExpireOpen` (periodically and at startup) charges any reservation whose report never arrived at its full reserved amount: a crashed mind or a lost response.
5. `Status` (admin endpoint `GET /v1/admin/budget`) reports:
   - period bounds;
   - settled and reserved totals;
   - remaining budget;
   - daily pace and today's spend;
   - the projected period total (run rate);
   - spend by model and mode;
   - `exhausted` and `pricingVerified`.

### Atomicity

- **Postgres:**
  - `Reserve` locks the period's `usage_periods` row with `SELECT … FOR UPDATE`, sums `usage_reservations.charged`, checks, then inserts, all in one transaction.
  - The conformance test runs 40 concurrent reservations against a budget for exactly 10, and exactly 10 succeed.
  - A mutation test confirmed the test fails without the row lock: 12 were granted.
- **Memory store** (development, tests, smoke): same semantics under a mutex. The same conformance suite (`budgettest.Run`) runs against both stores.

## Consequences

- The cap is conservative. Uncertainty is always charged at the upper bound and refunded on reconciliation.
- Startup without a database uses the memory store and logs a warning. Development only: its state is lost on restart, so a restart forgets spend. Unattended operation requires `SYMBIOS_DATABASE_URL`.
- The application cap does not protect against other usage on the same API key. Use a dedicated project and key, and reconcile against the provider's usage dashboard (manual for now).

## Open

- Models are decided (Terra 6.2 low for deliberation, Sol 6.2 high for reflection; ADR 0006). Still open: verified prices for both, the credit reset date and time zone, and whether the credits cover both models. These need the operator's approval before unattended operation.
- Automatic reconciliation against the provider usage API.
- Budget split between deliberation and reflection modes. The ledger records mode, but policy does not split yet. This matters now that reflection runs at high effort: without a reserved share, a day of frequent deliberation can exhaust the daily pace and starve the nightly reflection. Proposed for 1D: a per-mode share of the daily allowance.
