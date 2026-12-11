<script setup>
import BreachReplay from './components/BreachReplay.vue'
</script>

# Simulation replay

A scripted dig opens one cell under the lake’s edge. Step through the events recorded by Go to see when the creature acquires dirt, when water enters the opening, and when the lake level changes.

<BreachReplay />

The cross-section illustrates the edited column. Tick, sequence, cell material and reported lake levels come from the recorded event stream. Playback advances one event at a time, including events that share a tick.

<!-- sources:contracts/v1/fixtures/streams/breach-the-lake.jsonl -->
