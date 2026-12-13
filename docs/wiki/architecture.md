<script setup>
import ArchitectureFlow from './components/ArchitectureFlow.vue'
</script>

# How the island runs

Go owns world state. Closing the observer leaves the simulation running. Follow a script, trace rain through the ground or preview the planned cognition path.

<ArchitectureFlow />

## One simulation step

Live play, recovery and [World Lab](/lab) use the same scheduled kernel. The installed worlds advance in 100 ms steps. At tick 3,000 all six systems run in this order.

| System | Law | Every | What changes |
| --- | ---: | ---: | --- |
| Weather | 1 | 3,000 ticks | Each quadrant samples temperature, humidity, light, clouds, wind and rain. |
| Rain | 2 | 5 ticks | Elapsed rainfall enters the field budget once. Fractional amounts carry forward. |
| Soil | 3 | 3,000 ticks | Share water and nutrients separately using the opening canopy and soil sample. Limit nutrient requests to available reserve space. |
| Liquids | 7 | 5 ticks | Go ranks runoff outlets by surface height. Falls and pours onto dry ground share each pool’s discharge limit. |
| Vegetation | 2 | 3,000 ticks | Use the same supply for stress and growth. Decay old litter, return nutrients from maintenance, check space, disperse seeds and retire plants. |
| Actions | 3 | 1 tick | Go moves the creature and resolves its actions. |

Water that settles this interval changes plant exposure in the next one. A dig can open a path after liquids have run. The next water step can fill it and produce a separate event. [Step through a recorded breach](/simulation).

A water step can visit up to 8,192 positions while routing runoff. A search across a large flat can take several steps. Go records the beds it has explored and the queue of beds still to visit. In [two comparisons covering five island days each](/roadmap#plans-and-evidence), the optimized search kept the visit counts and event streams identical. The sampled days took 35% less time to simulate.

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

**Keep existing liquid law 7 saves.** The faster surface search preserves the order of beds in a checkpoint, even partway through a search. Recovery requires format 12, the same protocol, bundle and exact schedule, including soil law 3, liquid law 7 and vegetation law 2. When upgrading from laws 4, 5 or 6, keep the old store with its matching runtime and start a fresh store. Format 12 keeps the fractional nutrients due for return to litter. Missing weather, field, vegetation or external input records stop startup before Go commits new world history. An explicit empty input list is valid.

At 10 ticks per second the default schedule serializes a checkpoint each second. In the [review measurements](/roadmap#plans-and-evidence) one island checkpoint was about 8.76 MB. Keeping three copies bounds snapshot storage, while journal growth and total writes depend on the run. A 600-tick period cuts checkpoint frequency to once a minute and can leave up to 599 ticks to replay.

<!-- sources:internal/runtime/runtime.go internal/world/kernel.go internal/world/rain.go internal/world/soil.go internal/world/allocation.go internal/world/vegetation.go internal/world/waterbudget.go cmd/runtime/main.go internal/runtime/restore.go internal/world/step.go internal/store/worldlog.go internal/store/filelog/filelog.go internal/budget/ledger.go apps/mind/src/main.ts apps/mind/src/provider.ts apps/mind/src/rule-based.ts apps/web/src/observer.ts apps/web/src/scene/stream/ws.ts packages/contracts/src/stream.ts -->
