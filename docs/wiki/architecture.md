<script setup>
import ArchitectureFlow from './components/ArchitectureFlow.vue'
</script>

# How the island runs

Go owns the world. A browser can join, inspect it, and leave while simulation continues. Follow a scripted action through the current system, or switch to the planned cognition path.

<ArchitectureFlow />

## One simulation step

The runtime advances the world on a fixed clock. On this branch the liquid system runs before the action system. A dig can open a new flow path. The next due water step can fill it and produce a separate event. [Step through a recorded example](/simulation).

## Where the mind fits

The standalone TypeScript worker receives a bounded observation. Its rule-based provider can choose a proposal locally. Budgeted requests can use the OpenAI Responses adapter when configured. Model IDs come from operator configuration. The checkout’s example prices and IDs are synthetic. Production scheduling, persistent personal goals, and memory retrieval belong to the later creature phase.

## What survives a restart

Every tick that changes the world commits its events, command rows and, every 10 ticks, a checkpoint in one durable write. The runtime uses PostgreSQL when a database URL is set and a file store under `SYMBIOS_STORE_DIR` otherwise. A write that fails or stalls past 5 s stops the runtime rather than continuing on unsaved state. On restart it restores the latest checkpoint, replays the logged tail and checks every regenerated event against the log, then starts a new epoch that viewers follow. A world refuses to restart on another bundle, schedule or protocol, or on a replay that diverges.

<!-- sources:cmd/runtime/main.go internal/runtime/restore.go internal/world/kernel.go internal/world/step.go apps/mind/src/main.ts -->
