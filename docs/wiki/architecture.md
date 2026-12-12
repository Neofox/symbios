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
| Soil | 2 | 3,000 ticks | Allocate water and nutrients separately among competing roots using the opening canopy and soil sample. |
| Liquids | 4 | 5 ticks | Go admits bounded external sources, settles field exchanges and moves water. |
| Vegetation | 1 | 3,000 ticks | Apply grants, check available space, grow or lose plants, disperse seeds and return litter. |
| Actions | 3 | 1 tick | Go moves the creature and resolves its actions. |

Water that settles this interval changes plant exposure in the next one. A dig can open a path after liquids have run. The next water step can fill it and produce a separate event. [Step through a recorded breach](/simulation).

## What an observer sees

The live browser receives a snapshot, subsequent changes and durable events. It verifies a block download against the snapshot. The format 2 fingerprint includes mutable props and visible plants. A growth step can change many owners at once. The viewer stages all parts in order and publishes only when the complete batch agrees with the summary. Each creature receives a smaller [local observation](/actions). The private viewer pairs its own sample with the matching snapshot, tick and event cursor. That keeps exact soil and plant readings inside the experiment.

## Where the mind fits

The standalone TypeScript worker can propose a plan using local rules or a budgeted model request. Model IDs and verified prices come from operator configuration. Live actions currently come from command files. The production decision loop, persistent personal goals and memory retrieval belong to the later creature phase.

## What survives a restart

With no database URL or explicit store, history lives in memory and ends with the process. For persistence, choose a file store with `SYMBIOS_STORE=file` and `SYMBIOS_STORE_DIR`, or supply `SYMBIOS_DATABASE_URL` for PostgreSQL.

A durable tick commits its events, command records and any due checkpoint together. The default period is ten ticks. On restart Go restores the latest checkpoint, replays the logged tail and compares regenerated events before starting a new epoch. A crash can lose quiet ticks after the last durable record.

**Start protocol 6.0.0 with empty storage.** Keep earlier saves with their original runtime and bundle. Recovery requires format 11, the same protocol, bundle and exact schedule, including liquid law 4. Missing weather, field, vegetation or external input records stop startup before any write. An explicit empty input list is valid.

<!-- sources:internal/runtime/runtime.go internal/world/kernel.go internal/world/rain.go internal/world/soil.go internal/world/allocation.go internal/world/vegetation.go internal/world/waterbudget.go cmd/runtime/main.go internal/runtime/restore.go internal/world/step.go apps/mind/src/main.ts -->
