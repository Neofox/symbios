<script setup>
import BreachReplay from './components/BreachReplay.vue'
</script>

# Simulation replay

A scripted dig opens one cell under the lake’s edge. Step through the events recorded by Go to see when the creature acquires dirt, when water enters the opening, and when the lake level changes.

<BreachReplay />

The cross-section illustrates the edited column. Tick, sequence, cell material and reported lake levels come from the recorded event stream. Playback advances one event at a time, including events that share a tick.

## What happens after the recording?

The full island script opens the pond bank before the creature walks to the lake. The pond measures **370 mm** at tick 130. Water moves into the soil and the level drops to **368 mm** at tick 3,000, **366 mm** at tick 6,000 and **365 mm** at tick 9,000.

The W3.1 run reached rest at tick **10,215** after **1,686 flow events**. The pond held **6,658 L**. A visible fall can remain as an outlet after the level stabilizes. Watch changes in volume and flow events to tell whether a pool is still draining.

The W4 restart smoke test compares the pond with the durable water edits at the exact revision read by two observers. In one run both saw 365 mm at revision 1,704. A later level depends on soil exchange and flow.

A separate smoke trial starts the garden carrot one millisecond short of its maximum age. The original island export still verifies. At tick 3,000 the same growth law used in [World Lab](/lab) withers it. A late observer then compares a new download with the replayed events at its cursor.

To reproduce the full run, start the runtime with `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json` and a fresh world. For isolated water and soil experiments, open [World Lab](/lab).

<!-- sources:contracts/v1/fixtures/streams/breach-the-lake.jsonl docs/superpowers/plans/2026-12-12-world-3-1-foundation.md -->
