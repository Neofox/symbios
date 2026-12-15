# ADR 0020 — One unattended batch per processing station

W6 decision, 16 December 2026. Amends the [pre-W6 schedule](0018-pre-w6.md#versions-and-recovery)
and [checkpoint format](0019-checkpoint-15.md). [Workshop design](../superpowers/specs/2026-12-15-world-6-crafting-design.md#who-owns-a-batch)

## Context

The creature can leave a kiln or still after loading it. Each station
holds one paid batch until collection. The creature may be elsewhere,
asleep or busy when the batch becomes ready. The load is already a
completed command and its record can expire from the in-memory book.

## Decision

The runtime, replay and World Lab use the same
[production systems](../../internal/runtime/runtime.go) and action step.
At 100 ms per tick the kernel runs due systems in the order below.
All phases are zero.

| System | Law | Period in ticks |
| --- | --- | --- |
| weather | 1 | 3,000 |
| rain | 2 | 5 |
| soil | 4 | 3,000 |
| liquids | 8 | 5 |
| vegetation | 2 | 3,000 |
| resources | 1 | 1 |
| workshop | 1 | 1 |
| actions | 6 | 1 |

The [workshop step](../../internal/world/workshop.go) checks the earliest
deadline. It handles all batches due on this tick in ascending station
entity ID order. Resource renewals precede readiness. Creature actions
follow in ascending creature ID order. The workshop emits no progress
events. Pausing or stopping the process adds no simulation time.

Each transition emits one durable `station_job_changed` with the station
as subject and the original load ID and recipe in the payload.

1. **Loaded.** On completion of the 2,000 ms load, the action spends all
   inputs, including fuel, and installs the running job. Its due tick is
   the load completion tick plus `processMillis` divided by the step
   length, rounded up. Both deadlines must fit the exact simulated time
   range. A load at tick 40 with 60,000 ms of processing is due at 640.
2. **Ready.** On that tick the workshop marks the batch ready once.
   This event has no actor. Its correlation ID is the original load
   command ID. The load's terminal outcome and event sequences stay
   unchanged. The station remains occupied.
3. **Collected.** A separate 1,000 ms craft action names the station,
   recipe and original load. It credits the full output and clears the
   job together. A failed pickup leaves the batch intact.

Load and collection use the acting creature and their respective command
IDs for correlation. Their inventory and station events precede the
terminal status. The runtime [commits before publication](0005-durable-events-vs-transient-deltas.md).
Station changes alone leave block revisions untouched.

## Recovery and consequences

Use protocol **9.0.0**, block format **2** and checkpoint **16**.
Keep the 17 sections of the compact envelope. The entity section stores
the station's placed item and optional job with recipe ID, load command
ID, load completion tick, due tick and running or ready state. The
state hash includes these values. The pinned recipe defines the output.

Only an action can create a job in a running world. Opening entities
and explicit insertions must have no job. A station holding a batch
cannot be removed. On restore verify its construction, placed item,
model and processing capability, recipe, unique load ID and exact
timing. Require readiness precisely when the saved tick has reached
the deadline. Check a retained load against the job. A pruned record
does not prevent recovery.

Rebuild the running deadlines from the entities in tick and ID order.
Each staged clone owns its job records and its own deadline list.
A checkpoint at 639 in the example schedules one readiness event at
640. A checkpoint at 640 already includes the change.

Start with an empty store. Reject a different bundle, schedule,
protocol or checkpoint format before writing history. Intermediate
builds also need fresh stores. There is no migration.

## Alternatives

Keeping a creature action active for the whole firing would prevent
other work. A queue would require extra storage and ownership rules.
Saving a second copy of the deadlines would create two records that
could disagree after recovery.

## Verified example · 16 December 2026

The [island trip](../superpowers/evidence/2026-12-15-w6/trip.md) exercised
twelve loads, twelve readiness transitions and twelve pickups. Kiln
`ent_000005` took one log and two twigs from `cmd_trial0100` at tick
72,648. The creature made and placed a loom and a mill before the kiln
became ready at 73,248. Window 36 of the trial restores tick 73,247
and reproduces event 781. Separate pickup `cmd_trial0114` named
`collectLoadId` `cmd_trial0100` and credited one charcoal at 73,427.
Two [recorded views](../superpowers/evidence/2026-12-15-w6/viewer.md)
agreed on the ready job while the still was also processing a batch.
