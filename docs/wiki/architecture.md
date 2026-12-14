<script setup>
import ArchitectureFlow from './components/ArchitectureFlow.vue'
</script>

# How the island runs

Go owns world state. Closing the observer leaves the simulation running. Follow a script, trace rain through the ground or preview the planned cognition path.

<ArchitectureFlow />

## One simulation step

Live play, recovery and [World Lab](/lab) use the same scheduled kernel. The installed worlds advance in 100 ms steps. Actions run every tick, rain and liquids every five ticks, and weather, soil and vegetation every 3,000 ticks. Water that settles in one interval changes plant exposure in the next. [Step through a recorded breach](/simulation).

## What an observer sees

Each connection starts with one `hello` before world data. The 3D viewer gives the handshake and the wait for a usable snapshot separate 15-second limits. If either stalls it reconnects. A delayed snapshot from the same epoch cannot roll the view back. The viewer checks the block download against the snapshot. The format 2 fingerprint covers mutable props and visible plants. When a growth step changes many owners, the viewer stages the parts in order and publishes the batch only when it matches the summary.

Each creature receives a smaller [local observation](/actions). The private viewer pairs its own sample with the matching snapshot, tick and event cursor. Exact soil and plant readings stay inside the experiment. In a recorded run the viewer fetches ordered pages of population samples and checks that each belongs to the selected run. HTTP reads, including each history page, have a default 30-second limit.

## Where the mind fits

Live actions come from command files. The standalone TypeScript Mind can propose a plan. Its rules prioritize immediate needs, then available work, then waiting if offered. The worker uses inference only with a configured provider and a budget grant. A failed inference returns a failure with usage so the caller can account for the attempt.

The runtime exposes budget status at `/v1/admin/budget`. The ledger can reserve funds, settle usage and release unused grants. A late report with zero attempts can release even an expired reservation. Scheduling live decisions, managing grants for those calls and retrieving long-term memories are still planned.

## What survives a restart

With no database URL or explicit store, history lives in memory and ends with the process. For persistence, choose a file store with `SYMBIOS_STORE=file` and `SYMBIOS_STORE_DIR`, or supply `SYMBIOS_DATABASE_URL` for PostgreSQL.

Go commits a tick’s events, command records and any due checkpoint together. The default checkpoint period is ten ticks. A quiet tick between saves may leave no durable record. On restart Go restores the latest checkpoint, replays the logged tail and compares regenerated events before starting a new epoch. Quiet ticks after the last durable record can be lost in a crash.

PostgreSQL writes use the same dedicated connection that holds the world’s writer lock. Losing that session stops its writes. Reads use the pool. The file store keeps three checkpoints and a journal. It can recover a torn final write after a valid history. If startup rejects a damaged journal, preserve the entire directory for investigation.

**A save belongs to its runtime.** Recovery requires the same checkpoint format, protocol, bundle and exact schedule of laws. When a law changes, keep the old store with its matching runtime and start a fresh store. Missing weather, field, vegetation or external input records stop startup before Go commits new world history.

A shorter checkpoint period means less to replay after a crash and more data written. `SYMBIOS_CHECKPOINT_EVERY_TICKS` sets it.

<!-- sources:internal/runtime/runtime.go internal/world/kernel.go internal/world/rain.go internal/world/soil.go internal/world/allocation.go internal/world/vegetation.go internal/world/waterbudget.go cmd/runtime/main.go internal/runtime/restore.go internal/world/step.go internal/store/worldlog.go internal/store/filelog/filelog.go internal/budget/ledger.go apps/mind/src/main.ts apps/mind/src/provider.ts apps/mind/src/rule-based.ts apps/web/src/observer.ts apps/web/src/scene/stream/ws.ts packages/contracts/src/stream.ts -->
