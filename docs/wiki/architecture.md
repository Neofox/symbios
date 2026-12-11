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

On the block-world baseline, world events live in process memory. PostgreSQL can already store the usage ledger. Durable world checkpoints and event replay are the active W1 work described in the [roadmap](/roadmap).

<!-- sources:cmd/runtime/main.go internal/world/step.go apps/mind/src/main.ts -->
