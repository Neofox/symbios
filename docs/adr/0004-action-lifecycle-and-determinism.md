# ADR 0004: Action lifecycle, idempotency and determinism

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §2. **Code:** `internal/world/{lifecycle,step,state,rand}.go`; tests in `internal/world/world_test.go`.

## Decision

### Commands

`ActionCommand` carries:

- `commandId` (the issuer mints it; it is the idempotency key);
- `worldId` and `creatureId`;
- `issuer` (`mind | rule_fallback | reflex | admin | test_script`);
- `observedTick`, the revision of the observation the plan was made from;
- `expiresAtTick`;
- the typed `action` (an `ActionParams` union keyed on `kind`, one variant per `ActionKind`).

`CommandBook.Submit` applies these checks in order:

1. A known `commandId` returns the recorded outcome with `replayed: true` and has no side effects. Rejections are recorded too, so a retried bad command is rejected identically.
2. A wrong world is rejected with `invalid_params`.
3. `now > expiresAtTick` is rejected with `expired`.
4. `observedTick > now` is rejected with `stale_observation`: the issuer claims to have seen the future.
5. Otherwise the world `Validator` checks preconditions (target exists, in range, affordance, busy). Failure rejects with its reason code.
6. Otherwise the command is accepted.

### Lifecycle (`ActionStatus`)

```
requested ─▶ accepted ─▶ running ─▶ completed
     │           │           ├────▶ failed     (reason required)
     │           │           └────▶ cancelled  (reason required)
     │           └──────────────────▶ failed | cancelled
     └─▶ rejected (reason required)
```

- Terminal states are final, and every transition outside the table is refused.
- `ActionOutcome` reports `status`, `phase` (`approach | perform | finish`), `progress` in [0, 1], `appliedTick`, start and end ticks, `reasonCode`, and `eventSeqs`, the durable events this command produced.
- Stale plans are revalidated at execution: the 1A action systems re-run preconditions when an action moves from accepted to running and at each phase change.
- Long actions have bounded durations (`ActionDefinition.maxDurationMillis`) and declare whether they are `interruptible`.
- Cognition never claims an action happened. Only `action_status_changed` events from Go do.

### Dedupe retention

- The in-memory book keeps terminal records for `DefaultCommandRetentionTicks` = 864,000 ticks (one simulated day at 10 Hz). It is part of `State` and of every checkpoint.
- Durable dedupe beyond that window is the `commands` table, keyed on `command_id` (Wave 1B).

### Determinism

- **Fixed step:**
  - `Step` advances exactly one tick of `stepMillis` (100 ms);
  - biology and ecology systems run when `IsBioTick()` (every `bioStepMillis / stepMillis` ticks);
  - systems run in a fixed order.
- **Randomness:** only `world.Rand`, a seeded PCG from `math/rand/v2`. Its 16-byte state is serialized into every checkpoint.
- **Iteration:** entities are visited in ascending ID order. No map iteration may affect results.
- **Inputs are explicit:** commands, external environment values and the step count. There is no wall clock in `internal/world`; the import boundary test enforces this.
- **Verification:**
  - `State.Hash()` is a SHA-256 of a deterministic JSON v2 encoding;
  - same seed and same inputs give the same hash and the same event drafts;
  - a different seed gives a different hash;
  - checkpoint → restore → continue gives the same hash as running straight through.
- **Scope of the guarantee:** one binary on one CPU architecture. Go may fuse floating-point multiply-add (FMA) on arm64 but not on amd64. Cross-architecture replay would need explicit `float64()` rounding at fusion sites or fixed-point arithmetic, and that is not required for Genesis.

### Offline time

Offline time is not simulated retroactively. After a restart the world resumes from the last committed checkpoint, at the tick it had reached.

## Consequences

- Duplicate, expired and stale commands are safe by construction. Two competing commands for one creature are serialized by the tick loop, and the second gets `busy` from the validator (1A) unless it explicitly supersedes the first.
- Wave 1A adds systems (navigation, metabolism, ecology, action execution) behind the `System` interface without changing these rules.

## Alternatives

- Variable timestep: it would break determinism and replay.
- An ECS framework: premature. Explicit component structs keep the contracts and checkpoints readable.

## Open

- Wave 1A decides whether `supersedesCommandId` cancels a running action atomically, or only once the current action reaches an interruptible point.
