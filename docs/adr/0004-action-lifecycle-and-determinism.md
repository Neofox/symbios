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
- **The kernel (W1, 2026-12-11).** The runtime steps its systems through `world.Kernel`, built on `Scheduled`. Each system declares a `SystemSpec`: its law version, its phase, the systems it runs `After`, the state facets it reads and writes, and the event types it `Emits`. `NewKernel` keeps the list's order and refuses a plain `System`, an `After` naming itself or a later system (a name absent from the list is ignored), and a facet conflict not ordered through `After`. `Kernel.Step` runs a system only on ticks where `(tick − phase) % cadence == 0`. A drafted event whose type the system does not declare fails the tick. `Dirty` stays declared but is not consulted (the liquid step moves the ledger at rest). `State.Step` stays for tests.
- **Checkpoint v8 (W1).** At W1 `world.CheckpointVersion` was 8. It is 12 since W4.1 (W2 format 9, W3 10, W4 11; see the [ADR 0015 amendment](0015-vegetation.md#amended-2026-12-14-w41-and-liquid-laws)). Each later format kept the pinned fields below and refuses older formats with no migration. Beyond v7's clock, RNG, actions, command book, liquids and inputs, v8 pins `schedule` (each system's name, version, cadence and phase, in kernel order), `protocol` (exact match with `contracts.CurrentProtocolVersion`) and `eventCursor`, the last seq whose effects the checkpoint includes (saved, not hashed). A restore under another bundle, schedule (`world.ErrScheduleChanged`) or protocol is refused, and v7 is refused with no migration. A checkpoint is taken only at a tick boundary, after every system and the block stamps.
- **Randomness:** only `world.Rand`, a seeded PCG from `math/rand/v2`. Its 16-byte state is serialized into every checkpoint.
- **Iteration:** entities are visited in ascending ID order. No map iteration may affect results.
- **Inputs are explicit:** commands, external environment values and the step count. There is no wall clock in `internal/world`; the import boundary test enforces this.
- **Verification:**
  - `State.Hash()` is a SHA-256 of a deterministic JSON v2 encoding;
  - same seed and same inputs give the same hash and the same event drafts;
  - a different seed gives a different hash;
  - checkpoint → restore → continue gives the same hash as running straight through;
  - since W1, a restart restores the latest checkpoint and replays the durable log's tail to the same hash at the resume tick. After it, the durable log is the uninterrupted one with one `world_started {mode: restored}` inserted per restart and every later seq shifted (W1 J2; `TestBreachRestartMidDrain` in `cmd/runtime`). The hash itself differs after the resume point, because it covers seq-stamped block revisions and command `eventSeqs`.
- **Scope of the guarantee:** one binary on one CPU architecture. Go may fuse floating-point multiply-add (FMA) on arm64 but not on amd64. Cross-architecture replay would need explicit `float64()` rounding at fusion sites or fixed-point arithmetic, and that is not required for Genesis.

### Offline time

Offline time is not simulated retroactively. After a restart the world resumes at its last durable tick: the latest checkpoint, then the log's tail replayed (W1, ADR 0008 amendment). Event-free ticks after the last commit were never durable, so the restored world simulates them again; the time the process was down is never simulated.

## Consequences

- Duplicate, expired and stale commands are safe by construction. Two competing commands for one creature are serialized by the tick loop, and the second gets `busy` from the validator (1A) unless it explicitly supersedes the first.
- Wave 1A adds systems (navigation, metabolism, ecology, action execution) behind the `System` interface without changing these rules.

## Alternatives

- Variable timestep: it would break determinism and replay.
- An ECS framework: premature. Explicit component structs keep the contracts and checkpoints readable.

## Open

- Wave 1A decides whether `supersedesCommandId` cancels a running action atomically, or only once the current action reaches an interruptible point.

## Decided 2026-12-07 — executing move_to

Wave 1A owns admission and each movement step. Wave 1D calls
`State.SubmitAction(cmd, out)` at the current tick and registers
`world.MovementSystem{}` in the runtime. The runtime validates the generated
command, serializes submission with ticks and links committed
`action_status_changed` event sequence numbers back to the command book.
Replays produce the recorded outcome and no further events. A valid replacement
that explicitly names the same creature's interruptible move cancels it as
`superseded` during admission. A rejected replacement leaves the move active.

Walking covers up to 1.2 horizontal metres per simulated second, as in the
island walk fixture, capped by the creature's maximum speed. Go samples the
walking surface for height and turns the creature toward its direction of
travel. Arrival uses horizontal distance to the
specified position or current entity pivot. An omitted arrival radius means
an exact position or a 1 m approach to an entity. A supplied radius allows a
reachable point inside the circle, including a sub-cell approach to a blocker.
The world rechecks the route during execution and bounds the action by the
manifest duration. An active walk adds its remaining waypoints and progress
to the state hash and private format-3 checkpoint. Restoring with the same
terrain bundle continues the walk between cell centres. Terrain-bound states
with no active walk keep the format-2 encoding.

Older checkpoints can contain an accepted or running `move_to` in the
command book from before the movement system could execute it. If a new walk
starts in that world, private format 4 records those older command IDs
alongside the active walks. This preserves replay of their original outcomes.
On restore, each command scheduled for movement must have exactly one saved
route. An ordinary format-3 checkpoint must account for every active move.

For the scripted acceptance case an operator may supply a local JSON array of
generated `ActionCommand` values in `SYMBIOS_COMMAND_FILE`. The runtime validates
the whole file and submits commands in array order after the cold start event
at tick zero. A `test_script` issuer identifies these inputs. Normal starts
use an empty input list. The observer reads movement through snapshots and
semantic events. The scheduler can use the same runtime admission path later.
