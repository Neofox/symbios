<script setup>
import { ref } from 'vue'
import control from '../images/irrigation-control.jpg'
import treatment from '../images/irrigation-treatment.jpg'

// Both captured in the World Lab viewer at tick 72,000 with the carrot's bed selected.
// The panel on the left is the viewer's own probe, so every reading comes from Go.
const runs = [
  { name: 'Bank intact', image: control,
    description: 'The bank still blocks the channel. The selected carrot gets no water and drought limits it.' },
  { name: 'Channel open', image: treatment,
    description: 'Water reaches the carrot through the gap in the bank. Its roots receive their full request.' }
]
const selected = ref(runs[1])
</script>

<template>
  <figure class="stage comparison">
    <div class="controls" role="group" aria-label="Irrigation run">
      <button v-for="run in runs" :key="run.name" type="button"
        :aria-pressed="selected.name === run.name" @click="selected = run">{{ run.name }}</button>
      <small>Tick 72,000 · two simulated hours</small>
    </div>
    <a :href="selected.image" target="_blank" rel="noopener" aria-label="Open the full-size capture in a new tab">
      <img :src="selected.image" :alt="selected.description" width="1600" height="900" />
    </a>
    <figcaption aria-live="polite">{{ selected.description }} The panel shows the probe readings for the selected bed.</figcaption>
  </figure>
</template>

<style scoped>
.comparison { margin-inline: 0; }
.controls { align-items: center; }
.controls small { margin-left: auto; font-variant-numeric: tabular-nums; }
.comparison button[aria-pressed="true"] { background: #31563d; color: #fffbed; }
img { width: 100%; height: auto; margin: 1rem 0 .5rem; }
figcaption { font-size: .94rem; line-height: 1.5; }
</style>
