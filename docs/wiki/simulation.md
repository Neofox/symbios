<script setup>
import BreachReplay from './components/BreachReplay.vue'
</script>

# Simulation replay

A scripted dig opens one cell under the lake’s edge. Step through the events recorded by Go to see when the creature acquires dirt, when water enters the opening, and when the lake level changes.

<BreachReplay />

The cross-section illustrates the edited column. Tick, sequence, cell material and reported lake levels come from the recorded event stream. Playback advances one event at a time, including events that share a tick.

This is a short recorded stream. For a new run, try the [interactive lab](/lab) or start the runtime with `SYMBIOS_COMMAND_FILE=scripts/examples/breach.json` and a fresh world. In the W3.1 installed-island test the breach reached rest at tick **10,215** after **1,686 flow events**. The pond held **6,658 L** at **365 mm**. A visible fall can remain as an outlet after the water level stabilizes. Watch changes in volume and flow events to tell whether a pool is still draining.

<!-- sources:contracts/v1/fixtures/streams/breach-the-lake.jsonl -->
